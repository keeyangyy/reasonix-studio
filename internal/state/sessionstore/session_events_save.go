package sessionstore

import (
	"crypto/sha256"
	"errors"
	"log/slog"

	"reasonix/internal/contract/provider"
)

// compactSessionLogForSave folds an oversized event log into one replace event
// and refreshes the checkpoint. A compacted record over the replay payload
// limit falls back to an append, and a checkpoint rewrite failure keeps the save.
func compactSessionLogForSave(path string, msgs []provider.Message, digest [sha256.Size]byte, appendFrom int, revision int64) (bool, error) {
	if err := compactSessionEventLog(path, msgs, digest, revision, "compact"); err != nil {
		if !errors.Is(err, errEventRecordTooLarge) {
			return false, err
		}
		if err := appendSessionAppendEvent(path, appendFrom, msgs[appendFrom:], digest, revision); err != nil {
			return false, err
		}
		return appendSessionDisplayReadModel(path, msgs, appendFrom, revision)
	}
	if err := writeSessionMessages(path, msgs); err != nil {
		slog.Warn("session: keeping save after checkpoint rewrite failure", "path", path, "err", err)
	}
	return true, nil
}
