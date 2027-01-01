package sessionstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"reasonix/internal/base/fileutil"
	"reasonix/internal/contract/provider"
	"reasonix/internal/state/store"
)

// FoldSummary is the companion record beside a fold archive (fold-<hash>.md):
// the projection serving when that archive was written, without its system
// prompt (a reader brings the current one). A branch cut mid-conversation
// rebuilds its context from it instead of summarizing the span again.
type FoldSummary struct {
	// MD is the archive file this record belongs to (its base name).
	MD      string `json:"md,omitempty"`
	Trigger string `json:"trigger,omitempty"`
	// Messages is the serving projection body without its system prompt; empty
	// when the fold had no projection in service (a first fold, or one built
	// after a dropped projection).
	Messages          []provider.Message `json:"messages,omitempty"`
	CoveredCount      int                `json:"covered_count,omitempty"`
	CoveredPrefixHash string             `json:"covered_prefix_hash,omitempty"`
	SummaryHash       string             `json:"summary_hash,omitempty"`
	// SummaryInputCount is how many canonical messages the summary was written
	// over; a rebuild rejects a record whose input reached past the fork point.
	SummaryInputCount int       `json:"summary_input_count,omitempty"`
	ProjectionVersion uint64    `json:"projection_version,omitempty"`
	Generation        uint64    `json:"generation,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

// FoldSummaryPath is the companion path for a fold archive path: the same
// directory and base name, with the .summary.json suffix.
func FoldSummaryPath(archivePath string) string {
	archivePath = strings.TrimSpace(archivePath)
	if archivePath == "" {
		return ""
	}
	return strings.TrimSuffix(archivePath, ".md") + ".summary.json"
}

// WriteFoldSummary publishes rec beside the archive at archivePath. The write
// is atomic so a reader never sees half a record. A repeated span reuses the
// archive's content-hash name, so a differing record is kept under an
// occurrence name (fold-<hash>.2.summary.json) instead of replacing the
// projection snapshot already there.
func WriteFoldSummary(archivePath string, rec FoldSummary) error {
	path := FoldSummaryPath(archivePath)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if existing, err := ReadFoldSummary(archivePath); err == nil && existing != nil && !sameFoldSummary(*existing, rec) {
		path = nextFoldSummaryPath(path)
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return fileutil.AtomicWriteFileStrict(path, b, 0o644)
}

// nextFoldSummaryPath finds the first free occurrence name for a companion path.
func nextFoldSummaryPath(path string) string {
	base := strings.TrimSuffix(path, ".summary.json")
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s.%d.summary.json", base, i)
		// Any stat error yields the candidate: the write then fails boundedly
		// instead of this loop spinning forever on a persistent error.
		if _, err := os.Stat(candidate); err != nil {
			return candidate
		}
	}
}

// sameFoldSummary reports whether two records describe the same projection.
func sameFoldSummary(a, b FoldSummary) bool {
	return a.CoveredCount == b.CoveredCount && a.CoveredPrefixHash == b.CoveredPrefixHash &&
		a.SummaryHash == b.SummaryHash && a.SummaryInputCount == b.SummaryInputCount &&
		a.ProjectionVersion == b.ProjectionVersion && a.Generation == b.Generation &&
		len(a.Messages) == len(b.Messages) && reflect.DeepEqual(a.Messages, b.Messages)
}

// readFoldSummaryFile reads one companion record from its own path.
func readFoldSummaryFile(path string) (*FoldSummary, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rec FoldSummary
	if err := json.Unmarshal(b, &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

// ReadFoldSummary returns the record beside archivePath, or nil when the
// archive has none.
func ReadFoldSummary(archivePath string) (*FoldSummary, error) {
	path := FoldSummaryPath(archivePath)
	if path == "" {
		return nil, nil
	}
	return readFoldSummaryFile(path)
}

// RebuildCompactionStateFromFoldArchives installs on targetPath a projection
// rebuilt from sourcePath's fold records: the newest record whose covered
// prefix matches msgs and whose summary input ended by the fork supplies the
// body verbatim, led by this branch's own system prompt; the reader then
// splices msgs[covered:] live. Reports whether targetPath now holds one.
func RebuildCompactionStateFromFoldArchives(sourcePath, targetPath string, msgs []provider.Message) bool {
	if strings.TrimSpace(targetPath) == "" || len(msgs) == 0 {
		return false
	}
	if _, ok, err := LoadCompactionState(targetPath); err == nil && ok {
		return true
	}
	dir := store.SessionOutputsDir(sourcePath)
	if dir == "" {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	var best *FoldSummary
	var bestHash string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".summary.json") {
			continue
		}
		rec, err := readFoldSummaryFile(filepath.Join(dir, e.Name()))
		if err != nil || rec == nil || len(rec.Messages) == 0 {
			continue
		}
		// The summary was written over the whole visible history, not only the
		// covered prefix: reject a record whose input reached past the fork.
		if rec.SummaryInputCount <= 0 || rec.SummaryInputCount > len(msgs) {
			continue
		}
		cov := rec.CoveredCount
		if cov <= 0 || cov > len(msgs) || rec.CoveredPrefixHash == "" {
			continue
		}
		current := CoveredPrefixHash(msgs, cov)
		if current == "" {
			continue
		}
		if current != rec.CoveredPrefixHash {
			// A record written before the covered hash excluded the system
			// prompt still matches the legacy fingerprint; migrate on the way in.
			if LegacyCoveredPrefixHash(msgs, cov) != rec.CoveredPrefixHash {
				continue
			}
		}
		if best == nil || foldSummaryNewer(*rec, *best) {
			copied := *rec
			best = &copied
			bestHash = current
		}
	}
	if best == nil {
		return false
	}
	body := make([]provider.Message, 0, len(best.Messages)+1)
	if sys, ok := firstSystemMessage(msgs); ok {
		body = append(body, sys)
	}
	body = append(body, best.Messages...)
	st := CompactionState{
		Generation: best.Generation,
		Projection: ContextProjection{
			Messages:          body,
			ProjectionVersion: best.ProjectionVersion,
			CoveredCount:      best.CoveredCount,
			CoveredPrefixHash: bestHash,
			SummaryHash:       best.SummaryHash,
			SummaryInputCount: best.SummaryInputCount,
		},
		UpdatedAt: time.Now().UTC(),
	}
	if err := SaveCompactionState(targetPath, st); err != nil {
		slog.Warn("session: context projection not rebuilt from fold archive", "path", targetPath, "err", err)
		return false
	}
	return true
}

// foldSummaryNewer orders two companion records by when they were written,
// falling back to the projection generation they were taken from.
func foldSummaryNewer(a, b FoldSummary) bool {
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.After(b.CreatedAt)
	}
	return a.ProjectionVersion > b.ProjectionVersion
}

// firstSystemMessage is the canonical system prompt a rebuilt projection
// leads with: the archived body omits it so the reader brings the current one.
func firstSystemMessage(msgs []provider.Message) (provider.Message, bool) {
	for _, m := range msgs {
		if m.Role == provider.RoleSystem {
			return m, true
		}
	}
	return provider.Message{}, false
}
