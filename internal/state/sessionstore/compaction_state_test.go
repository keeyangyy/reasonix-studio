package sessionstore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"reasonix/internal/base/testenv"
	"reasonix/internal/contract/provider"
)

func TestCoveredPrefixHashIgnoresSystemPromptChanges(t *testing.T) {
	base := []provider.Message{
		{Role: provider.RoleSystem, Content: "sys one"},
		{Role: provider.RoleUser, Content: "question"},
		{Role: provider.RoleAssistant, Content: "answer"},
	}
	rebuilt := []provider.Message{
		{Role: provider.RoleSystem, Content: "sys two"},
		{Role: provider.RoleUser, Content: "question"},
		{Role: provider.RoleAssistant, Content: "answer"},
	}
	if CoveredPrefixHash(base, len(base)) != CoveredPrefixHash(rebuilt, len(rebuilt)) {
		t.Fatal("a rewritten system prompt changed the covered-prefix hash")
	}
	if LegacyCoveredPrefixHash(base, len(base)) == LegacyCoveredPrefixHash(rebuilt, len(rebuilt)) {
		t.Fatal("the legacy hash must keep counting the system prompt")
	}
	edited := []provider.Message{
		{Role: provider.RoleSystem, Content: "sys one"},
		{Role: provider.RoleUser, Content: "other question"},
		{Role: provider.RoleAssistant, Content: "answer"},
	}
	if CoveredPrefixHash(base, len(base)) == CoveredPrefixHash(edited, len(edited)) {
		t.Fatal("an edited conversation message kept the covered-prefix hash")
	}
	if SystemPromptFingerprint(base) == SystemPromptFingerprint(rebuilt) {
		t.Fatal("a rewritten system prompt kept the system fingerprint")
	}
	if SystemPromptFingerprint(base[1:]) != "" {
		t.Fatal("a conversation without a system message must fingerprint as empty")
	}
}

func TestInheritCompactionStateMigratesLegacyCoveredHash(t *testing.T) {
	canonical := []provider.Message{
		{Role: provider.RoleSystem, Content: "sys rebuilt"},
		{Role: provider.RoleUser, Content: "folded question"},
		{Role: provider.RoleAssistant, Content: "live answer"},
	}
	legacy := LegacyCoveredPrefixHash(canonical, 2)
	if legacy == CoveredPrefixHash(canonical, 2) {
		t.Fatal("fixture does not distinguish the legacy hash from the current one")
	}
	dir := testenv.TempDir(t)
	source := NewSessionPath(dir, "source")
	target := NewSessionPath(dir, "target")
	st := CompactionState{
		SchemaVersion: CompactionStateSchemaCurrent,
		LastReceipt: &ContextMaintenanceReceipt{
			Status: "applied", Action: "summary", CoveredPrefixHash: legacy,
		},
		Projection: ContextProjection{
			Messages:          []provider.Message{{Role: provider.RoleUser, Content: "<compaction-summary>\nsummary\n</compaction-summary>"}},
			ProjectionVersion: 4,
			CoveredCount:      2,
			CoveredPrefixHash: legacy,
		},
	}
	if err := SaveCompactionState(source, st); err != nil {
		t.Fatal(err)
	}
	if !InheritCompactionState(source, target, canonical) {
		t.Fatal("a legacy sidecar matching the conversation was not inherited")
	}
	got, ok, err := LoadCompactionState(target)
	if err != nil || !ok {
		t.Fatalf("load inherited state: ok=%v err=%v", ok, err)
	}
	if got.Projection.CoveredPrefixHash != CoveredPrefixHash(canonical, 2) {
		t.Fatalf("covered hash = %q, want the migrated %q", got.Projection.CoveredPrefixHash, CoveredPrefixHash(canonical, 2))
	}
	if got.LastReceipt == nil || got.LastReceipt.CoveredPrefixHash != got.Projection.CoveredPrefixHash {
		t.Fatalf("last receipt kept a stale covered hash: %+v", got.LastReceipt)
	}
}

func TestLoadCompactionStateReadsOtherReleaseSchemas(t *testing.T) {
	cases := []struct {
		name        string
		body        string
		unsupported bool
	}{
		{"1.x schema 4", `{"schema_version":4,"projection":{"messages":[{"role":"user","content":"s"}],"covered_count":1,"covered_prefix_hash":"h"}}`, false},
		{"1.x schema 4 with a pinned checkpoint", `{"schema_version":4,"projection":{"messages":[{"role":"user","content":"s"}],"covered_count":1,"covered_prefix_hash":"h","pinned_context_hash":"sha256:ab"}}`, true},
		{"unknown schema", `{"schema_version":99,"projection":{"messages":[]}}`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(testenv.TempDir(t), "s.jsonl")
			if err := os.WriteFile(ContextStatePath(path), []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			st, ok, err := LoadCompactionState(path)
			if tc.unsupported {
				if !errors.Is(err, ErrContextSchemaUnsupported) || ok {
					t.Fatalf("load = ok %v, err %v; want ErrContextSchemaUnsupported", ok, err)
				}
				return
			}
			if err != nil || !ok || !st.Foreign() || st.Projection.CoveredPrefixHash != "h" {
				t.Fatalf("load = %+v, ok %v, err %v", st, ok, err)
			}
		})
	}
}
