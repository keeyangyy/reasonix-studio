package agent

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"

	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
)

// Summary generation on a fold: one request with the session's own model,
// appended after the folded prefix so the provider can reuse its KV cache.
// The cap covers reasoning models too: reasoning tokens count against the same
// output budget, and a digest only written after several thousand thinking
// tokens still has to fit alongside them.
const (
	summaryOutputMaxTokens   = 32768 // max digest output; shared windows shrink it
	minSummaryOutputTokens   = 512
	summaryReasoningMaxBytes = 32768 // byte cap for a surfaced reasoning-only digest
	// summaryHeading opens the stand-in message a fold leaves in context; it
	// stays stable so a digest is recognizable wherever it was made.
	summaryHeading = "Summary of the earlier conversation (older messages were compacted to save context):"
	// summaryArchiveNote sits between the heading and the digest when the
	// archive pointer leads the message.
	summaryArchiveNote = "This summary condenses the archive above; consult the archive for the details."
	// legacySummaryHeading keeps the older wrapper for a fold that only held an
	// earlier digest and therefore has no archive file to point at.
	legacySummaryHeading = "Summary of earlier conversation (older messages were compacted to save context):"
	// noSummaryNotice follows the archive pointer when the summarizer produced
	// nothing: the archive is then the whole stand-in.
	noSummaryNotice = "No summary was produced for this compaction. The archive above is the complete verbatim record — read it to recover the information you need before continuing."
	// noSummaryNoticeLegacy is the no-archive wording: nothing was moved out,
	// so the pointer to read is the earlier digest itself.
	noSummaryNoticeLegacy = "No summary was produced for this compaction; read the archive below if you need details from before this point."
)

var (
	errSummaryOutputTruncated = errors.New("summarizer output truncated")
	errSummaryOutputTooLong   = errors.New("summarizer output exceeds the output budget")
	errSummaryInputTooLarge   = errors.New("summary input does not fit the context window")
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

// summaryOutputBudget is the digest's output token cap: 32768 normally, capped
// by the configured total output budget when one is set, and at most a quarter
// of a shared/unknown window (with a 512 floor) otherwise.
func (a *contextWindow) summaryOutputBudget() int {
	budget := summaryOutputMaxTokens
	if configured := a.configuredOutputBudget(a.maxOutputTokens); configured > 0 && configured < budget {
		budget = configured
	}
	if !sharesContextWindow(a.svc.prov) {
		return budget
	}
	window := a.effectiveContextWindow()
	if window <= 0 {
		return budget
	}
	return min(budget, max(window/4, minSummaryOutputTokens))
}

func summaryInstruction(instructions string) string {
	instruction := summaryCompactionInstruction
	if focus := strings.TrimSpace(instructions); focus != "" {
		instruction += "\n\nAdditional focus for this compaction (prioritize keeping this):\n" + focus
	}
	return instruction
}

// summaryRequest builds the one summary call as the sampling request itself
// (same visible messages, projection, interception, tools, format, mode and
// effort) with the compaction instruction appended last as its own user turn.
// The request is therefore the provider's cached prefix plus one new message:
// the summary is the model's normal reply to a normal conversation turn.
func (a *contextWindow) summaryRequest(ctx context.Context, visible []provider.Message, instructions string) (provider.Request, error) {
	// The sampling request runs over the agent context (jobs manager, memory
	// queue, plan mode); manual compaction arrives with a plain caller context
	// and would otherwise drop contextual tools from its prefix.
	ctx = a.withAgentContext(ctx)
	messages := append([]provider.Message(nil), provider.ModelMessages(visible)...)
	messages = a.providerProjectionMessages(messages)
	for i := range messages {
		messages[i].CreatedAt = 0
	}
	var err error
	messages, err = a.interceptContextPrepare(ctx, messages)
	if err != nil {
		return provider.Request{}, err
	}
	var schemas []provider.ToolSchema
	if a.svc.tools != nil {
		schemas = a.svc.tools.ProviderSchemas(ctx)
	}
	req := provider.Request{
		Messages:       messages,
		Tools:          schemas,
		MaxTokens:      a.summaryOutputBudget(),
		Temperature:    provider.OptionalTemperature(a.temperature),
		ResponseFormat: responseFormatFromRequest(ctx),
		Summary:        true,
	}
	req, err = a.interceptProviderRequest(ctx, req)
	if err != nil {
		return provider.Request{}, err
	}
	// Host-owned fields set after the extension ruling, as the sampling request
	// does: the marker keeps the provider off prefix continuation, and a replaced
	// request must not lose the session's mode or its switched depth.
	req.Summary = true
	req.Mode = a.sess.mode.get()
	if level := a.sess.effort.get(); level != "" {
		req.EffortOverride = level
	}
	trailing := append(append([]provider.Message(nil), req.Messages...), provider.Message{
		Role: provider.RoleUser, Content: summaryInstruction(instructions),
	})
	// Same provider role projection as the sampling request: a strict provider
	// coalesces the instruction into the trailing user run rather than seeing
	// two adjacent user messages.
	req.Messages = a.providerProjectionMessages(trailing)
	return req, nil
}

// summaryInputFits checks that the folded prefix, the instruction, the reserved
// framing and the digest output all fit the context window before a request is sent.
func (a *contextWindow) summaryInputFits(req provider.Request) bool {
	window := a.effectiveContextWindow()
	if window <= 0 {
		return true
	}
	input := a.estimatedRequestTokens(req)
	if !sharesContextWindow(a.svc.prov) {
		// Independent completion windows do not spend the input window on the
		// digest output, so only the prompt has to fit.
		return input+protocolReserveTokens <= window
	}
	return input+req.MaxTokens+protocolReserveTokens <= window
}

// sameFold reports whether the compaction.prepare hook left the fold unchanged.
func sameFold(a, b []provider.Message) bool { return reflect.DeepEqual(a, b) }

// summaryFoldView is the summary input for a fold the compaction.prepare hook
// replaced: the hook's messages, led by the original system prompt.
func summaryFoldView(visible, fold []provider.Message) []provider.Message {
	out := make([]provider.Message, 0, len(fold)+1)
	if len(visible) > 0 && visible[0].Role == provider.RoleSystem && (len(fold) == 0 || fold[0].Role != provider.RoleSystem) {
		out = append(out, visible[0])
	}
	return append(out, fold...)
}

// summaryViewForFold returns the summary request view for a fold: the shared
// sampling view, unless the compaction.prepare hook replaced the fold, in
// which case the hook's messages drive the summary input.
func (a *contextWindow) summaryViewForFold(history, hookFold []provider.Message, replaced bool) []provider.Message {
	view := a.summaryVisible(history)
	if !replaced {
		return view
	}
	return summaryFoldView(view, hookFold)
}

// summarizeFold sends exactly one summary request (no retries). Any error,
// truncation, empty or overlong output is reported to the caller, which falls
// back to the archive pointer alone. Usage from the call (including a failed
// one) is finalized and emitted once to the normal accounting sink; calls
// counts billed summarizer calls for the receipt.
func (a *contextWindow) summarizeFold(ctx context.Context, visible []provider.Message, instructions string) (summary string, usage *provider.Usage, calls int, err error) {
	if a.svc.prov == nil {
		return "", nil, 0, fmt.Errorf("summary unavailable")
	}
	req, err := a.summaryRequest(ctx, visible, instructions)
	if err != nil {
		return "", nil, 0, err
	}
	budget := a.summaryOutputBudget()
	if clipped, ok, budgetErr := a.effectiveOutputBudget(req); budgetErr != nil {
		return "", nil, 0, fmt.Errorf("%w: %w", errSummaryInputTooLarge, budgetErr)
	} else if ok && clipped > 0 {
		req.MaxTokens = clipped
	}
	if req.MaxTokens > budget {
		req.MaxTokens = budget
	}
	if req.MaxTokens < 256 {
		return "", nil, 0, fmt.Errorf("summary output budget too small (%d tokens)", req.MaxTokens)
	}
	if !a.summaryInputFits(req) {
		return "", nil, 0, fmt.Errorf("%w: summary input and output do not fit the context window", errSummaryInputTooLarge)
	}
	return a.runSummaryStream(ctx, req, req.MaxTokens)
}

// runSummaryStream drains one summary request: text chunks stream to the
// compaction card as CompactionProgress, a thinking model that returns only
// reasoning still yields a digest, and truncation, empty or overlong output
// fails once for the caller's fallback.
func (a *contextWindow) runSummaryStream(ctx context.Context, req provider.Request, budget int) (summary string, usage *provider.Usage, calls int, err error) {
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
	// A new stream replaces whatever preview the card still carries (a failed
	// attempt, a previous fragment or merge) before its own deltas arrive.
	a.svc.sink.Emit(event.Event{Kind: event.CompactionProgress})
	ch, err := a.svc.prov.Stream(ctx, req)
	if err != nil {
		return "", nil, 0, err
	}
	calls = 1
	var b, reasoning strings.Builder
	finishReason := ""
	toolCalls := 0
	for {
		select {
		case <-ctx.Done():
			return "", usage, calls, ctx.Err()
		case chunk, ok := <-ch:
			if !ok {
				if finishReason == "length" || (usage != nil && usage.FinishReason == "length") {
					return "", usage, calls, fmt.Errorf("%w: provider reached the output token limit (%d tokens)", errSummaryOutputTruncated, req.MaxTokens)
				}
				text := strings.TrimSpace(b.String())
				if text == "" {
					// Thinking providers may answer with reasoning_content only:
					// surface it unless the reply also reached for tools, since that
					// reasoning is private chain-of-thought, not digest material.
					r := strings.TrimSpace(reasoning.String())
					if r == "" || toolCalls > 0 {
						return "", usage, calls, fmt.Errorf("summarizer returned empty output")
					}
					return truncateSummaryReasoning(r), usage, calls, nil
				}
				if summaryOutputExceeds(a, text, usage, budget) {
					return "", usage, calls, fmt.Errorf("%w (%d tokens)", errSummaryOutputTooLong, budget)
				}
				return text, usage, calls, nil
			}
			switch chunk.Type {
			case provider.ChunkText:
				b.WriteString(chunk.Text)
				a.svc.sink.Emit(event.Event{Kind: event.CompactionProgress, Text: chunk.Text})
			case provider.ChunkReasoning:
				reasoning.WriteString(chunk.Text)
			case provider.ChunkToolCallStart, provider.ChunkToolCall:
				toolCalls++
			case provider.ChunkUsage:
				usage = chunk.Usage
			case provider.ChunkDone:
				if chunk.FinishReason != "" {
					finishReason = chunk.FinishReason
				}
			case provider.ChunkError:
				return "", usage, calls, chunk.Err
			}
		}
	}
}

func truncateSummaryReasoning(s string) string {
	if len(s) <= summaryReasoningMaxBytes {
		return s
	}
	cut := summaryReasoningMaxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// summaryOutputExceeds judges the digest body, not the completion total:
// reasoning tokens spend the same output budget but are not part of the
// briefing and must not make a valid digest look overlong.
func summaryOutputExceeds(a *contextWindow, summary string, _ *provider.Usage, budget int) bool {
	if budget <= 0 {
		return false
	}
	return a.textTokens(summary) > budget
}
