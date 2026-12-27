package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"reasonix/internal/contract/provider"
)

// Chunked summary recovery: when one summary request hits the output limit or
// the provider's context limit, the fold is split into smaller fragments that
// are summarized one at a time and merged into one briefing. Smaller fragments
// keep each reply short enough that the briefing still fits, even for a
// reasoning model that spends most of its budget thinking.
const (
	maxChunkedSummaryChunks = 12
	maxChunkedSummaryDepth  = 3
)

const summaryMergeSystem = `You merge partial compaction briefings into one durable resume briefing.
Keep every fact, identifier, path, number and hard constraint from every part; remove duplicates; keep the seven Markdown headings
("## Standing facts & constraints", "## Goal", "## Decisions & rationale", "## Files & code", "## Commands & outcomes", "## Errors & fixes", "## Pending & next step").
Do NOT invent anything not present in the parts. Output only the merged Markdown briefing. Do not call tools. Do not output reasoning.
Write the merged briefing in Simplified Chinese; keep the headings in English and keep identifiers, file paths, commands and numbers exactly as written.`

// summarySizeFailure reports a failure that a smaller summarizer input fixes:
// output truncation, output over the budget, or the provider's own context
// limit reply.
func summarySizeFailure(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, errSummaryOutputTruncated) ||
		errors.Is(err, errSummaryOutputTooLong) ||
		errors.Is(err, errSummaryInputTooLarge) ||
		provider.IsContextOverflow(err)
}

// summaryGroup is one unit that must stay together for the provider: an
// assistant message with tool calls and the tool results answering it.
type summaryGroup []provider.Message

// summaryGroups partitions fold into provider-safe units. Other messages form
// a unit of their own.
func summaryGroups(fold []provider.Message) []summaryGroup {
	groups := make([]summaryGroup, 0, len(fold))
	var group summaryGroup
	var pending map[string]bool
	for _, m := range fold {
		if m.LocalOnly {
			continue
		}
		if pending == nil {
			group = summaryGroup{m}
			pending = map[string]bool{}
			for _, tc := range m.ToolCalls {
				if tc.ID != "" {
					pending[tc.ID] = true
				}
			}
			if len(pending) == 0 {
				groups = append(groups, group)
				group = nil
				pending = nil
			}
			continue
		}
		group = append(group, m)
		if m.Role == provider.RoleTool && m.ToolCallID != "" {
			delete(pending, m.ToolCallID)
		}
		for _, tc := range m.ToolCalls {
			if tc.ID != "" {
				pending[tc.ID] = true
			}
		}
		if len(pending) == 0 {
			groups = append(groups, group)
			group = nil
			pending = nil
		}
	}
	if len(group) > 0 {
		groups = append(groups, group)
	}
	return groups
}

func flattenSummaryGroups(groups []summaryGroup) []provider.Message {
	n := 0
	for _, g := range groups {
		n += len(g)
	}
	out := make([]provider.Message, 0, n)
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

// summaryChunkInputLimit is the per-fragment input ceiling: whatever the window
// leaves after the digest budget, the instruction and the system prompt, with
// headroom for the tool schemas the aligned request carries. Zero means the
// window is unknown and the fold is split by message groups only.
func (a *contextWindow) summaryChunkInputLimit() int {
	window := a.effectiveContextWindow()
	if window <= 0 {
		return 0
	}
	room := window - protocolReserveTokens
	if sharesContextWindow(a.svc.prov) {
		room -= a.summaryOutputBudget()
	}
	if room <= 0 {
		return 0
	}
	return max(1024, room*3/4)
}

func (a *contextWindow) splitSummaryGroups(groups []summaryGroup, limit int) [][]provider.Message {
	if limit <= 0 {
		return [][]provider.Message{flattenSummaryGroups(groups)}
	}
	var chunks [][]provider.Message
	var cur []provider.Message
	curTokens := 0
	for _, g := range groups {
		tokens := a.estimatedPromptTokens(g)
		if len(cur) > 0 && curTokens+tokens > limit {
			chunks = append(chunks, cur)
			cur = nil
			curTokens = 0
		}
		cur = append(cur, g...)
		curTokens += tokens
	}
	if len(cur) > 0 {
		chunks = append(chunks, cur)
	}
	return chunks
}

// summarizeFoldChunked summarizes a fold that a single summary request could
// not handle, fragment by fragment, and merges the fragment briefings. Any
// fragment that still hits a size failure is halved (bounded by depth).
func (a *contextWindow) summarizeFoldChunked(ctx context.Context, fold []provider.Message, instructions string) (string, *provider.Usage, int, error) {
	groups := summaryGroups(fold)
	if len(groups) < 2 {
		return "", nil, 0, fmt.Errorf("fold has too few messages to split for a chunked summary")
	}
	chunks := a.splitSummaryGroups(groups, a.summaryChunkInputLimit())
	if len(chunks) < 2 {
		mid := len(groups) / 2
		chunks = [][]provider.Message{flattenSummaryGroups(groups[:mid]), flattenSummaryGroups(groups[mid:])}
	}
	if len(chunks) > maxChunkedSummaryChunks {
		return "", nil, 0, fmt.Errorf("fold needs %d summary fragments (max %d)", len(chunks), maxChunkedSummaryChunks)
	}
	parts := make([]string, 0, len(chunks))
	var usage *provider.Usage
	calls := 0
	for i, chunk := range chunks {
		text, chunkUsage, chunkCalls, err := a.summarizeFoldChunk(ctx, chunk, chunkedFragmentInstruction(i+1, len(chunks), instructions), 0)
		usage = mergeSummaryUsage(usage, chunkUsage)
		calls += chunkCalls
		if err != nil {
			return "", usage, calls, fmt.Errorf("summary fragment %d/%d: %w", i+1, len(chunks), err)
		}
		parts = append(parts, text)
	}
	merged, mergeUsage, mergeCalls, err := a.summarizeSummaryParts(ctx, parts, instructions)
	usage = mergeSummaryUsage(usage, mergeUsage)
	calls += mergeCalls
	return merged, usage, calls, err
}

func (a *contextWindow) summarizeFoldChunk(ctx context.Context, chunk []provider.Message, instructions string, depth int) (string, *provider.Usage, int, error) {
	text, usage, calls, err := a.summarizeFold(ctx, chunk, instructions)
	if err == nil || !summarySizeFailure(err) || depth >= maxChunkedSummaryDepth {
		return text, usage, calls, err
	}
	groups := summaryGroups(chunk)
	if len(groups) < 2 {
		return "", usage, calls, err
	}
	mid := len(groups) / 2
	left, leftUsage, leftCalls, leftErr := a.summarizeFoldChunk(ctx, flattenSummaryGroups(groups[:mid]), instructions, depth+1)
	usage = mergeSummaryUsage(usage, leftUsage)
	calls += leftCalls
	if leftErr != nil {
		return "", usage, calls, leftErr
	}
	right, rightUsage, rightCalls, rightErr := a.summarizeFoldChunk(ctx, flattenSummaryGroups(groups[mid:]), instructions, depth+1)
	usage = mergeSummaryUsage(usage, rightUsage)
	calls += rightCalls
	if rightErr != nil {
		return "", usage, calls, rightErr
	}
	merged, mergeUsage, mergeCalls, mergeErr := a.summarizeSummaryParts(ctx, []string{left, right}, instructions)
	return merged, mergeSummaryUsage(usage, mergeUsage), calls + mergeCalls, mergeErr
}

func chunkedFragmentInstruction(index, total int, instructions string) string {
	focus := fmt.Sprintf("This is part %d of %d of a longer conversation being compacted in fragments. Summarize THIS part under the same headings; a later pass merges the fragment briefings.", index, total)
	if extra := strings.TrimSpace(instructions); extra != "" {
		focus += "\n\n" + extra
	}
	return focus
}

// summarizeSummaryParts merges fragment briefings into one final briefing. The
// request carries no session prefix and no tool schemas: it is a host-side
// reduction of text already produced, not a replay of the conversation.
func (a *contextWindow) summarizeSummaryParts(ctx context.Context, parts []string, instructions string) (string, *provider.Usage, int, error) {
	if len(parts) == 1 {
		return parts[0], nil, 0, nil
	}
	if a.svc.prov == nil {
		return "", nil, 0, fmt.Errorf("summary unavailable")
	}
	var b strings.Builder
	b.WriteString("Merge the following partial compaction briefings into one durable briefing.")
	for i, part := range parts {
		fmt.Fprintf(&b, "\n\n--- briefing %d ---\n%s", i+1, part)
	}
	if focus := strings.TrimSpace(instructions); focus != "" {
		b.WriteString("\n\nAdditional focus for this compaction (prioritize keeping this):\n" + focus)
	}
	req := provider.Request{
		Messages: []provider.Message{
			{Role: provider.RoleSystem, Content: summaryMergeSystem},
			{Role: provider.RoleUser, Content: b.String()},
		},
		MaxTokens:   a.summaryOutputBudget(),
		Temperature: provider.OptionalTemperature(a.temperature),
		Summary:     true,
		Mode:        a.sess.mode.get(),
	}
	if level := a.sess.effort.get(); level != "" {
		req.EffortOverride = level
	}
	budget := a.summaryOutputBudget()
	if clipped, ok, budgetErr := a.effectiveOutputBudget(req); budgetErr == nil && ok && clipped > 0 {
		req.MaxTokens = clipped
	}
	if req.MaxTokens > budget {
		req.MaxTokens = budget
	}
	if req.MaxTokens < 256 {
		return "", nil, 0, fmt.Errorf("summary output budget too small (%d tokens)", req.MaxTokens)
	}
	return a.runSummaryStream(ctx, req, req.MaxTokens)
}

// mergeSummaryUsage adds two usage records of one summary transaction. A nil
// record contributes nothing; RequestCount zero means one request.
func mergeSummaryUsage(a, b *provider.Usage) *provider.Usage {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	return &provider.Usage{
		PromptTokens:            a.PromptTokens + b.PromptTokens,
		CompletionTokens:        a.CompletionTokens + b.CompletionTokens,
		TotalTokens:             a.TotalTokens + b.TotalTokens,
		CacheHitTokens:          a.CacheHitTokens + b.CacheHitTokens,
		CacheMissTokens:         a.CacheMissTokens + b.CacheMissTokens,
		CacheWriteTokens:        a.CacheWriteTokens + b.CacheWriteTokens,
		CacheWriteBilledTokens:  a.CacheWriteBilledTokens + b.CacheWriteBilledTokens,
		ReasoningTokens:         a.ReasoningTokens + b.ReasoningTokens,
		Estimated:               a.Estimated && b.Estimated,
		RequestCount:            max(1, a.RequestCount) + max(1, b.RequestCount),
		ServerToolRequests:      a.ServerToolRequests + b.ServerToolRequests,
		ContextPromptTokens:     a.ContextPromptTokens + b.ContextPromptTokens,
		ContextCompletionTokens: a.ContextCompletionTokens + b.ContextCompletionTokens,
		ContextReasoningTokens:  a.ContextReasoningTokens + b.ContextReasoningTokens,
		ContextCacheHitTokens:   a.ContextCacheHitTokens + b.ContextCacheHitTokens,
		ContextCacheMissTokens:  a.ContextCacheMissTokens + b.ContextCacheMissTokens,
	}
}
