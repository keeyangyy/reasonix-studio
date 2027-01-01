package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"reasonix/internal/contract/provider"
	"reasonix/internal/state/sessionstore"
	"reasonix/internal/state/store"
)

// A fold moves the earlier conversation into a file and leaves a pointer; the
// model that continues knows what it still needs, so it reads the archive
// itself instead of inheriting a digest.

// outputsDir is where content moved out of context is parked: beside the
// transcript when there is one, the archive the agent inherited otherwise, and
// failing both the scratch directory. read_file reaches all three.
func (a *contextWindow) outputsDir() string {
	if dir := store.SessionOutputsDir(a.sessionPath()); dir != "" {
		return dir
	}
	if root := strings.TrimSpace(a.archiveDir); root != "" {
		return filepath.Join(root, "outputs")
	}
	return sessionstore.ScratchOutputsDir()
}

// archiveOriginalMessages drops earlier compaction summaries from the fold:
// a digest already condenses content the archive holds, so repeating it would
// duplicate the record.
func archiveOriginalMessages(msgs []provider.Message) []provider.Message {
	out := make([]provider.Message, 0, len(msgs))
	for _, m := range msgs {
		if !isCompactionSummary(m) {
			out = append(out, m)
		}
	}
	return out
}

// foldToArchive asks one summary of the visible context (the sampling request
// plus the instruction), then writes the fold's original messages verbatim to
// a content-named archive file. Earlier digests are not written to the archive
// (the originals are already there); the returned text stands in for the fold.
func (a *contextWindow) foldToArchive(ctx context.Context, fold, visible []provider.Message, instructions string) (foldSummary, error) {
	res := foldSummary{Mode: CompactionModeArchived, Spans: 1, FoldTokens: a.summaryInputTokens(fold)}
	archived := archiveOriginalMessages(fold)
	if len(archived) == 0 {
		// The fold held only an earlier digest: there is no original message
		// to archive, so the new digest stands alone without an archive file.
		summary, usage, calls, err := a.summarizeFold(ctx, visible, instructions)
		res.Usage = usage
		if err != nil {
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			res.Text = legacySummaryHeading + "\n" + noSummaryNoticeLegacy
			return res, nil
		}
		res.Mode = CompactionModeSummarized
		res.Calls = calls
		res.Text = legacySummaryHeading + "\n" + summary
		return res, nil
	}
	body := renderTranscriptVerbatim(archived)
	if strings.TrimSpace(body) == "" {
		return res, fmt.Errorf("archive: nothing to archive")
	}
	summary, usage, calls, err := a.summarizeFold(ctx, visible, instructions)
	res.Usage = usage
	sum := sha256.Sum256([]byte(body))
	name := "fold-" + hex.EncodeToString(sum[:6]) + ".md"
	var path string
	var werr error
	for _, dir := range []string{a.outputsDir(), sessionstore.ScratchOutputsDir()} {
		if dir == "" {
			continue
		}
		if werr = os.MkdirAll(dir, 0o755); werr == nil {
			path = filepath.Join(dir, name)
			if werr = os.WriteFile(path, []byte(body), 0o644); werr == nil {
				break
			}
		}
		path = ""
	}
	if path == "" {
		if werr == nil {
			werr = fmt.Errorf("nowhere to write")
		}
		return res, fmt.Errorf("archive: %w", werr)
	}
	res.ArchivePath = path
	if err != nil {
		if ctx.Err() != nil {
			res.Text = archivePointer(path, len(archived), instructions, false)
			return res, ctx.Err()
		}
		// No retry: a failed or over-limit summary leaves the verbatim archive
		// pointer as the whole interface, with a note that no summary exists.
		res.Text = archivePointer(path, len(archived), instructions, false) + "\n\n" + noSummaryNotice
		return res, nil
	}
	res.Mode = CompactionModeSummarized
	res.Calls = calls
	res.Text = archivePointer(path, len(archived), instructions, true) + "\n\n" +
		summaryHeading + "\n" + summaryArchiveNote + "\n" + summary
	return res, nil
}

// archiveFoldSummary records the projection that was serving when this fold's
// archive was written, as a companion record beside the md file. A branch
// created mid-conversation later can rebuild the same context from it. A
// failed write never fails the fold.
func (a *contextWindow) archiveFoldSummary(archivePath, trigger string, state sessionstore.CompactionState, serving bool) {
	if archivePath == "" {
		return
	}
	rec := sessionstore.FoldSummary{
		MD:        filepath.Base(archivePath),
		Trigger:   trigger,
		CreatedAt: time.Now().UTC(),
	}
	if serving {
		rec.Messages = projectionBodyWithoutSystem(state.Projection.Messages)
		rec.CoveredCount = state.Projection.CoveredCount
		rec.CoveredPrefixHash = state.Projection.CoveredPrefixHash
		rec.SummaryHash = state.Projection.SummaryHash
		rec.SummaryInputCount = state.Projection.SummaryInputCount
		rec.ProjectionVersion = state.Projection.ProjectionVersion
		rec.Generation = state.Generation
	}
	_ = sessionstore.WriteFoldSummary(archivePath, rec)
}

// projectionBodyWithoutSystem copies a projection body without its system
// prompt: whoever rebuilds from the record supplies the current prompt.
func projectionBodyWithoutSystem(msgs []provider.Message) []provider.Message {
	out := make([]provider.Message, 0, len(msgs))
	for _, m := range msgs {
		if m.Role == provider.RoleSystem {
			continue
		}
		out = append(out, m)
	}
	return out
}

func archivePointer(path string, n int, instructions string, summarized bool) string {
	var b strings.Builder
	record := "They were archived, not summarized: the record is complete and verbatim."
	if summarized {
		record = "They were archived verbatim; the digest stays in context and is not repeated in the archive: the original record is complete."
	}
	fmt.Fprintf(&b, "%d earlier original message(s) were moved out of this conversation to free context. %s\n\n", n, record)
	fmt.Fprintf(&b, "Archive: %s\n\n", path)
	b.WriteString("Read it with read_file (a window at a time when it is long) or search it with grep for a name, path or keyword. " +
		"The archive records the whole transcript: [user] and [assistant] are the conversation text; [assistant calls <name>] <arguments> lines are the tool calls the assistant made, and each [tool <name> result] block is that call's output. " +
		"To recover context, read the [user] and [assistant] text first, and consult the tool results only where you need the commands, files or errors. " +
		"Before you continue, recover from it the goal, the decisions made, the files touched and what remains, and say what you will do next. Do not guess what it contains.")
	if focus := strings.TrimSpace(instructions); focus != "" {
		b.WriteString("\n\nWhat the user asked you to keep in focus: " + focus)
	}
	return b.String()
}
