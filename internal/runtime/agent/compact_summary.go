package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
)

// Summary generation on a fold: one request with the session's own model,
// appended after the folded prefix so the provider can reuse its KV cache.
const (
	summaryOutputMaxTokens = 8192 // max digest output; shared windows shrink it
	minSummaryOutputTokens = 512
)

var (
	errSummaryOutputTruncated = errors.New("summarizer output truncated")
	errSummaryOutputTooLong   = errors.New("summarizer output exceeds the output budget")
)

// summaryCompactionInstruction is reasonix-wails' compactionInstruction verbatim,
// plus one line requiring Simplified Chinese prose while keeping the headings.
const summaryCompactionInstruction = `Compact the preceding conversation prefix into a durable resume briefing.
Write under these exact headings, omitting a heading only if it has no content:

## Standing facts & constraints
Everything the user stated that still governs the work — names, paths, IDs, versions, tokens, preferences, and hard "never do X" rules — in their own words. Be exhaustive; this is the durable contract, so prefer over- to under-including.

## Goal
The user's request and intent.

## Decisions & rationale
Key choices made so far and why — so they are not re-litigated or reversed.

## Files & code
Files read or modified, with the specific facts that matter: signatures, line locations, data shapes, and exact edits applied. Be concrete; this is what lets the agent act without re-reading everything.

## Commands & outcomes
Commands run (builds, tests, git) and their relevant results — what passed, what failed, and the error text that matters.

## Errors & fixes
Problems hit and how they were resolved (or not), so the same dead ends are not repeated.

## Pending & next step
What is still in progress or unstarted, and the single most concrete next action to take.

Rules: be terse — bullet points and fragments, not prose. Preserve identifiers, paths, and numbers exactly. Merge valid facts from any existing <compaction-summary> and remove facts superseded by later messages. The summary may end with a "## Folded work index" section whose lines start "- #n"; those lines are host-written addresses, not facts: do not merge, rewrite, renumber, or cite them, and do not copy the section into your output. Do NOT invent anything not present in the messages; if something is unknown, leave it out rather than guessing. Output only the structured Markdown briefing. Do not call tools. Do not output reasoning.

Write the summary body in Simplified Chinese. Keep the seven section headings above in English, and keep identifiers, file paths, commands, and numbers exactly as written.`

const noSummaryNotice = "No summary was produced for this compaction; read the archive below if you need details from before this point."

// summaryOutputBudget is the digest's output token cap: 8192 normally, and at
// most a quarter of a shared/unknown window (with a 512 floor) otherwise.
func (a *contextWindow) summaryOutputBudget() int {
	if !sharesContextWindow(a.svc.prov) {
		return summaryOutputMaxTokens
	}
	window := a.effectiveContextWindow()
	if window <= 0 {
		return summaryOutputMaxTokens
	}
	return min(summaryOutputMaxTokens, max(window/4, minSummaryOutputTokens))
}

func summaryInstruction(instructions string) string {
	instruction := summaryCompactionInstruction
	if focus := strings.TrimSpace(instructions); focus != "" {
		instruction += "\n\nAdditional focus for this compaction (prioritize keeping this):\n" + focus
	}
	return instruction
}

// summaryRequest builds the one summary call: the folded prefix verbatim (with
// its system prompt) plus the instruction as the final user turn. The prefix is
// left untouched so the provider's cache for it can be reused.
func (a *contextWindow) summaryRequest(fold []provider.Message, instructions string) provider.Request {
	prefix := append([]provider.Message(nil), fold...)
	if len(prefix) == 0 || prefix[0].Role != provider.RoleSystem {
		visible := a.modelVisibleMessages()
		if len(visible) > 0 && visible[0].Role == provider.RoleSystem {
			prefix = append([]provider.Message{visible[0]}, prefix...)
		}
	}
	messages := append([]provider.Message(nil), provider.ModelMessages(prefix)...)
	for i := range messages {
		messages[i].CreatedAt = 0
	}
	messages = append(messages, provider.Message{Role: provider.RoleUser, Content: summaryInstruction(instructions)})
	return provider.Request{
		Messages:    messages,
		MaxTokens:   a.summaryOutputBudget(),
		Temperature: provider.OptionalTemperature(a.temperature),
		Summary:     true,
	}
}

// summaryInputFits checks that the folded prefix, the instruction, the reserved
// framing and the digest output all fit the context window before a request is sent.
func (a *contextWindow) summaryInputFits(req provider.Request) bool {
	window := a.effectiveContextWindow()
	if window <= 0 {
		return true
	}
	input := a.estimatedRequestTokens(req)
	return input+a.summaryOutputBudget()+protocolReserveTokens <= window
}

// summarizeFold sends exactly one summary request (no retries). Any error,
// truncation, empty or overlong output is reported to the caller, which falls
// back to the archive pointer alone. Usage from the call (including a failed
// one) is finalized and emitted once to the normal accounting sink.
func (a *contextWindow) summarizeFold(ctx context.Context, fold []provider.Message, instructions string) (summary string, usage *provider.Usage, err error) {
	if a.svc.prov == nil {
		return "", nil, fmt.Errorf("summary unavailable")
	}
	req := a.summaryRequest(fold, instructions)
	if !a.summaryInputFits(req) {
		return "", nil, fmt.Errorf("summary input and output do not fit the context window")
	}
	budget := a.summaryOutputBudget()
	if req.MaxTokens > budget {
		req.MaxTokens = budget
	}
	if req.MaxTokens < 256 {
		return "", nil, fmt.Errorf("summary output budget too small (%d tokens)", req.MaxTokens)
	}
	ctx = provider.WithIndependentRequestAttemptCounter(ctx)
	defer func() {
		usage = provider.UsageWithRequestAttemptCount(ctx, usage)
		if usage == nil || (usage.TotalTokens <= 0 && usage.RequestCount <= 0) {
			return
		}
		a.svc.sink.Emit(event.Event{
			Kind: event.Usage, ModelRef: a.modelRef, Usage: usage,
			Pricing: a.svc.pricing, UsageSource: event.UsageSourceCompaction,
		})
	}()
	ch, err := a.svc.prov.Stream(ctx, req)
	if err != nil {
		return "", nil, err
	}
	var b strings.Builder
	finishReason := ""
	for {
		select {
		case <-ctx.Done():
			return "", usage, ctx.Err()
		case chunk, ok := <-ch:
			if !ok {
				if finishReason == "length" || (usage != nil && usage.FinishReason == "length") {
					return "", usage, fmt.Errorf("%w: provider reached the output token limit (%d tokens)", errSummaryOutputTruncated, req.MaxTokens)
				}
				text := strings.TrimSpace(b.String())
				if text == "" {
					return "", usage, fmt.Errorf("summarizer returned empty output")
				}
				if summaryOutputExceeds(a, text, usage, budget) {
					return "", usage, fmt.Errorf("%w (%d tokens)", errSummaryOutputTooLong, budget)
				}
				return text, usage, nil
			}
			switch chunk.Type {
			case provider.ChunkText:
				b.WriteString(chunk.Text)
			case provider.ChunkUsage:
				usage = chunk.Usage
			case provider.ChunkDone:
				if chunk.FinishReason != "" {
					finishReason = chunk.FinishReason
				}
			case provider.ChunkError:
				return "", usage, chunk.Err
			}
		}
	}
}

func summaryOutputExceeds(a *contextWindow, summary string, usage *provider.Usage, budget int) bool {
	if budget <= 0 {
		return false
	}
	if usage != nil && usage.CompletionTokens > budget {
		return true
	}
	return a.textTokens(summary) > budget
}
