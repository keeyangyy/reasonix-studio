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

// LatestCompaction is the last completed compaction recorded for a session.
// It lives beside the session's checkpoints (<session>.ckpt/latest-compaction.json)
// so a reopened session can render the compression card the live event stream
// delivered, without replaying the wire log.
type LatestCompaction struct {
	Trigger          string `json:"trigger,omitempty"`
	Messages         int    `json:"messages"`
	Summary          string `json:"summary"`
	SourceTokens     int    `json:"sourceTokens,omitempty"`
	ProjectionTokens int    `json:"projectionTokens,omitempty"`
	// AnchorMsgIndex is the canonical message index the fold covered up to: the
	// card is drawn after that message. -1 means no anchor is known.
	AnchorMsgIndex int `json:"anchorMsgIndex"`
	// CoveredCount/CoveredPrefixHash bind the record to the canonical prefix it
	// compacted; a rewind that rewrites that prefix invalidates the card.
	CoveredCount      int    `json:"coveredCount,omitempty"`
	CoveredPrefixHash string `json:"coveredPrefixHash,omitempty"`
	UpdatedAt         string `json:"updatedAt,omitempty"`
}

// LatestCompactionPath is the sidecar path for sessionPath; empty when the
// session has no transcript path yet.
func LatestCompactionPath(sessionPath string) string {
	if sessionPath == "" {
		return ""
	}
	return filepath.Join(store.SessionCheckpointDir(sessionPath), "latest-compaction.json")
}

// WriteLatestCompaction records the most recent completed compaction for a
// session. The publish is atomic so a concurrent reader sees a whole record,
// and a failed write leaves the previous record intact.
func WriteLatestCompaction(sessionPath string, rec LatestCompaction) error {
	path := LatestCompactionPath(sessionPath)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	rec.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return fileutil.AtomicWriteFileStrict(path, b, 0o644)
}

// ReadLatestCompaction returns the session's recorded compaction, or nil when
// the session has none (or no path yet).
func ReadLatestCompaction(sessionPath string) (*LatestCompaction, error) {
	path := LatestCompactionPath(sessionPath)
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
	var rec LatestCompaction
	if err := json.Unmarshal(b, &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}
