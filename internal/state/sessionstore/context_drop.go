package sessionstore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"reasonix/internal/base/fileutil"
	"reasonix/internal/state/store"
)

// ContextDropRecord says why an installed projection stopped being used: the
// last drop of one session's fold, left on disk beside its checkpoints so the
// next occurrence can be explained without reproducing it.
type ContextDropRecord struct {
	// Stage is where the drop was noticed: "load" when a bound session's saved
	// fold did not match, "runtime" when the view widened mid-run.
	Stage  string    `json:"stage,omitempty"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`

	ProjectionVersion uint64 `json:"projection_version,omitempty"`
	CoveredCount      int    `json:"covered_count,omitempty"`
	CoveredPrefixHash string `json:"covered_prefix_hash,omitempty"`
	SummaryHash       string `json:"summary_hash,omitempty"`
	CanonicalCount    int    `json:"canonical_count,omitempty"`
	LineageStored     string `json:"lineage_stored,omitempty"`
	LineageCurrent    string `json:"lineage_current,omitempty"`
	LineageOK         bool   `json:"lineage_ok,omitempty"`
}

// ContextDropPath is where the last projection drop of sessionPath is
// recorded: beside the session's checkpoints, next to latest-compaction.json.
func ContextDropPath(sessionPath string) string {
	if sessionPath == "" {
		return ""
	}
	return filepath.Join(store.SessionCheckpointDir(sessionPath), "context-drop.json")
}

// WriteContextDrop records the last projection drop for a session. The publish
// is atomic and a failed write leaves any previous record intact.
func WriteContextDrop(sessionPath string, rec ContextDropRecord) error {
	path := ContextDropPath(sessionPath)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if rec.At.IsZero() {
		rec.At = time.Now().UTC()
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return fileutil.AtomicWriteFileStrict(path, b, 0o644)
}

// ReadContextDrop returns the last projection drop recorded for a session, or
// nil when none was.
func ReadContextDrop(sessionPath string) (*ContextDropRecord, error) {
	path := ContextDropPath(sessionPath)
	if path == "" {
		return nil, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rec ContextDropRecord
	if err := json.Unmarshal(b, &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}
