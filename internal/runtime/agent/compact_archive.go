package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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

// foldToArchive writes the fold verbatim, tries one summary request, and
// returns the text that stands in for it: the summary followed by the pointer,
// or the pointer alone with a note that no summary was produced. The file is
// named by its content, so folding the same span twice finds the same file.
func (a *contextWindow) foldToArchive(ctx context.Context, fold []provider.Message, instructions string) (foldSummary, error) {
	res := foldSummary{Mode: CompactionModeArchived, Spans: 1, FoldTokens: a.summaryInputTokens(fold)}
	body := renderTranscriptVerbatim(fold)
	if strings.TrimSpace(body) == "" {
		return res, fmt.Errorf("archive: nothing to archive")
	}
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
	summary, usage, calls, err := a.summarizeFold(ctx, fold, instructions)
	if err != nil && ctx.Err() == nil && summarySizeFailure(err) {
		// One reply hitting the output or window limit is recovered through
		// smaller fragments; the archive pointer stays the final fallback.
		chunked, chunkUsage, chunkCalls, chunkErr := a.summarizeFoldChunked(ctx, fold, instructions)
		usage = mergeSummaryUsage(usage, chunkUsage)
		calls += chunkCalls
		if chunkErr == nil {
			summary, err = chunked, nil
			res.Spans = 2
		}
	}
	res.Usage = usage
	if err != nil {
		if ctx.Err() != nil {
			res.Text = archivePointer(path, len(fold), instructions, false)
			return res, ctx.Err()
		}
		// No retry: a failed or over-limit summary leaves the verbatim archive
		// pointer as the whole interface, with a note that no summary exists.
		res.Text = noSummaryNotice + "\n\n" + archivePointer(path, len(fold), instructions, false)
		return res, nil
	}
	res.Mode = CompactionModeSummarized
	res.Calls = calls
	res.Text = summary + "\n\n" + archivePointer(path, len(fold), instructions, true)
	return res, nil
}

func archivePointer(path string, n int, instructions string, summarized bool) string {
	var b strings.Builder
	record := "They were archived, not summarized: the record is complete and verbatim."
	if summarized {
		record = "They were archived verbatim: the record is complete."
	}
	fmt.Fprintf(&b, "%d earlier message(s) were moved out of this conversation to free context. %s\n\n", n, record)
	fmt.Fprintf(&b, "Archive: %s\n\n", path)
	b.WriteString("Read it with read_file (a window at a time when it is long) or search it with grep for a name, path or keyword. Before you continue, recover from it the goal, the decisions made, the files touched and what remains, and say what you will do next. Do not guess what it contains.")
	if focus := strings.TrimSpace(instructions); focus != "" {
		b.WriteString("\n\nWhat the user asked you to keep in focus: " + focus)
	}
	return b.String()
}
