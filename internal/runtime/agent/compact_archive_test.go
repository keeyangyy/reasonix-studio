package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/event"
	"reasonix/internal/contract/provider"
	"reasonix/internal/contract/tool"
	"reasonix/internal/state/sessionstore"
)

func archiveAgent(t *testing.T, sess *sessionstore.Session, sink event.Sink) (*Agent, *countingProvider, string) {
	t.Helper()
	prov := &countingProvider{reply: "## Standing facts\n- a summarizer was asked"}
	dir := testenv.TempDir(t)
	a := New(prov, tool.NewRegistry(), sess, Options{
		ContextWindow: 200_000, CompactRatio: 0.8, SessionPath: filepath.Join(dir, "session.jsonl"),
		WorkspaceID: "ws", ModelRef: "p/m",
		ArchiveDir: testenv.TempDir(t),
	}, sink)
	return a, prov, dir
}

// A fold is archived and summarized: one summarizer request carries the folded
// prefix verbatim, the archive lands beside the transcript, and the model
// sees the summary followed by the pointer.
func TestAFoldIsSummarizedAndPointsAtItsFile(t *testing.T) {
	sess := foldableSessionOverForce(60)
	for i := range sess.Messages {
		if sess.Messages[i].Role == provider.RoleAssistant {
			sess.Messages[i].Content = "decided: keep the public API stable"
		}
	}
	var done event.Compaction
	a, prov, dir := archiveAgent(t, sess, event.FuncSink(func(e event.Event) {
		if e.Kind == event.CompactionDone {
			done = e.Compaction
		}
	}))

	verdict, err := a.CompactNow(context.Background(), CompactRequest{Instructions: "the API contract"})
	if err != nil {
		t.Fatalf("CompactNow: %v", err)
	}
	if !verdict.Compacted() {
		t.Fatalf("verdict = %+v, want a fold", verdict)
	}
	if len(prov.got) != 1 {
		t.Fatalf("the fold made %d summarizer request(s), want exactly one", len(prov.got))
	}
	req := prov.got[0]
	if !req.Summary {
		t.Fatal("the summary request is not marked Summary")
	}
	if len(req.Messages) < 2 || req.Messages[0].Role != provider.RoleSystem {
		t.Fatalf("the summary request does not start with the system prompt: %+v", req.Messages)
	}
	instruction := req.Messages[len(req.Messages)-1]
	if instruction.Role != provider.RoleUser || !strings.Contains(instruction.Content, "Compact the preceding conversation prefix") || !strings.Contains(instruction.Content, "the API contract") {
		t.Fatalf("the summary request does not end with the summary instruction and focus:\n%s", instruction.Content)
	}

	summary := done.Summary
	if !strings.Contains(summary, "a summarizer was asked") {
		t.Fatalf("the compaction text dropped the generated summary:\n%s", summary)
	}
	if !strings.Contains(summary, "archived verbatim; the digest stays in context and is not repeated in the archive") || !strings.Contains(summary, "read_file") {
		t.Fatalf("the pointer does not tell the model to read the archive:\n%s", summary)
	}
	if !strings.Contains(summary, "the API contract") {
		t.Fatalf("the pointer dropped the requested focus:\n%s", summary)
	}
	if pointerAt, headAt, digestAt := strings.Index(summary, "earlier original message(s) were moved out of this conversation"), strings.Index(summary, summaryHeading), strings.Index(summary, "a summarizer was asked"); pointerAt < 0 || headAt < 0 || digestAt < 0 || pointerAt > headAt || headAt > digestAt {
		t.Fatalf("the archive pointer must lead and the digest follow its heading:\n%s", summary)
	}
	if !strings.Contains(summary, summaryArchiveNote) {
		t.Fatalf("the digest is missing the archive note:\n%s", summary)
	}
	if !strings.Contains(summary, "[assistant calls <name>] <arguments>") || !strings.Contains(summary, "read the [user] and [assistant] text first") {
		t.Fatalf("the archive guide is missing from the pointer:\n%s", summary)
	}

	files, err := filepath.Glob(filepath.Join(dir, "session.outputs", "fold-*.md"))
	if err != nil || len(files) != 1 {
		t.Fatalf("archive files = %v (%v), want exactly one beside the transcript", files, err)
	}
	if !strings.Contains(summary, files[0]) {
		t.Fatalf("the pointer does not name %s:\n%s", files[0], summary)
	}
	body, err := os.ReadFile(files[0])
	if err != nil || !strings.Contains(string(body), "decided: keep the public API stable") {
		t.Fatalf("the archive does not hold the folded work verbatim (%v)", err)
	}
	visible := a.window().modelVisibleMessages()
	if len(visible) >= len(sess.Messages) {
		t.Fatalf("nothing left the context: %d visible of %d", len(visible), len(sess.Messages))
	}
	carried := false
	for _, m := range visible {
		if isCompactionSummary(m) && strings.Contains(m.Content, "a summarizer was asked") && strings.Contains(m.Content, files[0]) {
			if strings.Index(m.Content, "Archive: ") > strings.Index(m.Content, summaryHeading) {
				t.Fatalf("the model-visible message must lead with its archive pointer:\n%s", m.Content)
			}
			carried = true
		}
	}
	if !carried {
		t.Fatalf("the model-visible compaction summary does not carry both the summary and the pointer: %+v", visible)
	}
}

// What the host keeps for display only never reaches the model, so it never
// reaches the archive the model reads back either.
func TestAnArchiveNeverHoldsLocalOnlyOutput(t *testing.T) {
	sess := foldableSessionOverForce(60)
	local := provider.Message{Role: provider.RoleAssistant, Content: "local-only output that must stay out", LocalOnly: true}
	sess.Messages = append(sess.Messages[:20], append([]provider.Message{local}, sess.Messages[20:]...)...)
	a, _, _ := archiveAgent(t, sess, event.Discard)

	if _, err := a.CompactNow(context.Background(), CompactRequest{}); err != nil {
		t.Fatalf("CompactNow: %v", err)
	}
	files, _ := filepath.Glob(filepath.Join(a.window().outputsDir(), "fold-*.md"))
	if len(files) == 0 {
		t.Fatal("no archive written")
	}
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil || strings.Contains(string(body), "local-only output that must stay out") {
			t.Fatalf("the archive %s holds display-only output (%v)", f, err)
		}
	}
}

// Nothing of the conversation is held back: after a fold between turns the
// context is the system prompt and the one pointer, the first user turn, the
// recent turns and the user's own words included, and the archive has them all.
func TestAFoldRetainsNothingButThePointer(t *testing.T) {
	sess := &sessionstore.Session{Messages: []provider.Message{
		{Role: provider.RoleSystem, Content: "sys"},
		{Role: provider.RoleUser, Content: "FIRST-TURN codeword blue-whale"},
		{Role: provider.RoleAssistant, Content: "ok " + strings.Repeat("filler ", 200)},
		{Role: provider.RoleUser, Content: "SECOND-TURN deadline friday"},
		{Role: provider.RoleAssistant, Content: "noted " + strings.Repeat("filler ", 200)},
		{Role: provider.RoleUser, Content: "LAST-TURN owner lin"},
		{Role: provider.RoleAssistant, Content: "done " + strings.Repeat("filler ", 200)},
	}}
	a, _, dir := archiveAgent(t, sess, event.Discard)
	verdict, err := a.CompactNow(context.Background(), CompactRequest{})
	if err != nil || !verdict.Compacted() {
		t.Fatalf("CompactNow = %+v, %v; want a fold", verdict, err)
	}
	visible := a.window().modelVisibleMessages()
	if len(visible) != 2 || visible[0].Role != provider.RoleSystem || !isCompactionSummary(visible[1]) {
		t.Fatalf("visible = %+v, want the system prompt and one pointer", visible)
	}
	for _, word := range []string{"blue-whale", "friday", "owner lin"} {
		if strings.Contains(visible[1].Content, word) {
			t.Fatalf("the pointer carries %q; it must only point", word)
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "session.outputs", "fold-*.md"))
	if len(files) != 1 {
		t.Fatalf("archive files = %v", files)
	}
	body, _ := os.ReadFile(files[0])
	for _, word := range []string{"blue-whale", "friday", "owner lin"} {
		if !strings.Contains(string(body), word) {
			t.Fatalf("the archive lost %q", word)
		}
	}
}

// A later fold carries the previous digest in its projection; that digest must
// not be repeated in the new archive file (its originals are already there or
// in the older archive), and the earlier archive stays untouched.
func TestSecondArchiveOmitsThePreviousSummary(t *testing.T) {
	sess := foldableSessionOverForce(40)
	for i := range sess.Messages {
		if sess.Messages[i].Role == provider.RoleAssistant && sess.Messages[i].Content != "" {
			sess.Messages[i].Content = "original marker alpha " + strings.Repeat("word ", 400)
		}
	}
	a, _, dir := archiveAgent(t, sess, event.Discard)
	if verdict, err := a.CompactNow(context.Background(), CompactRequest{}); err != nil || !verdict.Compacted() {
		t.Fatalf("first CompactNow = %+v, %v; want a fold", verdict, err)
	}
	first, _ := filepath.Glob(filepath.Join(dir, "session.outputs", "fold-*.md"))
	if len(first) != 1 {
		t.Fatalf("first archive files = %v, want one", first)
	}
	firstBody, err := os.ReadFile(first[0])
	if err != nil {
		t.Fatalf("read first archive: %v", err)
	}
	for range 3 {
		a.sess.conversation.Add(provider.Message{Role: provider.RoleAssistant, Content: "original marker beta " + strings.Repeat("word ", 120)})
		a.sess.conversation.Add(provider.Message{Role: provider.RoleUser, Content: "continue"})
	}
	if verdict, err := a.CompactNow(context.Background(), CompactRequest{}); err != nil || !verdict.Compacted() {
		t.Fatalf("second CompactNow = %+v, %v; want a fold", verdict, err)
	}
	all, _ := filepath.Glob(filepath.Join(dir, "session.outputs", "fold-*.md"))
	if len(all) != 2 {
		t.Fatalf("archive files = %v, want two", all)
	}
	second := ""
	for _, f := range all {
		if f != first[0] {
			second = f
		}
	}
	secondBody, err := os.ReadFile(second)
	if err != nil {
		t.Fatalf("read second archive: %v", err)
	}
	if strings.Contains(string(secondBody), "<compaction-summary>") {
		t.Fatalf("the second archive repeats a compaction summary:\n%s", secondBody)
	}
	if !strings.Contains(string(secondBody), "original marker beta") {
		t.Fatalf("the second archive lost its original messages")
	}
	again, err := os.ReadFile(first[0])
	if err != nil || string(again) != string(firstBody) {
		t.Fatalf("the first archive changed after the second fold (%v)", err)
	}
}

// A fold that contains only an earlier digest has no original messages to
// archive: it must not write a summary back into an archive file.
func TestArchiveOfOnlyAnEarlierSummaryWritesNoFile(t *testing.T) {
	a, prov, _ := archiveAgent(t, foldableSessionOverForce(4), event.Discard)
	fold := []provider.Message{formatSummaryMessage("old digest alpha")}
	visible := a.window().modelVisibleMessages()
	res, err := a.window().foldToArchive(context.Background(), fold, visible, "")
	if err != nil {
		t.Fatalf("foldToArchive: %v", err)
	}
	if len(prov.got) != 1 {
		t.Fatalf("summary requests = %d, want exactly one", len(prov.got))
	}
	if archivedFolds(a) != 0 {
		t.Fatalf("archive files = %d, want none for a summary-only fold", archivedFolds(a))
	}
	if res.Text == "" || strings.Contains(res.Text, "Archive:") || strings.Contains(res.Text, "<compaction-summary>") {
		t.Fatalf("summary-only fold text should be the digest without a pointer: %q", res.Text)
	}
	if !strings.HasPrefix(res.Text, legacySummaryHeading+"\n") {
		t.Fatalf("summary-only fold text should keep the legacy heading: %q", res.Text)
	}
}
