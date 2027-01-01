package cli

import (
	"strings"
	"testing"
)

func TestDocsCommandShowsTopicsAndSections(t *testing.T) {
	index := captureStdout(t, func() {
		if rc := docsCommand(nil); rc != 0 {
			t.Fatalf("docs rc = %d, want 0", rc)
		}
	})
	if !strings.Contains(index, "上手指南") || !strings.Contains(index, "权限") || !strings.Contains(index, "退出码") {
		t.Fatalf("docs index missing topics:\n%s", index)
	}

	section := captureStdout(t, func() {
		if rc := docsCommand([]string{"权限"}); rc != 0 {
			t.Fatalf("docs 权限 rc = %d, want 0", rc)
		}
	})
	if !strings.Contains(section, "默认姿态") || !strings.Contains(section, "--permission-mode") {
		t.Fatalf("docs 权限 missing the permission section:\n%s", section)
	}

	exit := captureStdout(t, func() {
		if rc := docsCommand([]string{"退出码"}); rc != 0 {
			t.Fatalf("docs 退出码 rc = %d, want 0", rc)
		}
	})
	if !strings.Contains(exit, "文件夹未被信任") || !strings.Contains(exit, "| `4` |") {
		t.Fatalf("docs 退出码 missing the exit code table:\n%s", exit)
	}
}

func TestDocsCommandSearchesByKeywordAndLanguage(t *testing.T) {
	found := captureStdout(t, func() {
		if rc := docsCommand([]string{"read-only"}); rc != 0 {
			t.Fatalf("docs keyword rc = %d, want 0", rc)
		}
	})
	if strings.Contains(found, "没有找到") || !strings.Contains(found, " — ") || !strings.Contains(found, "read-only") {
		t.Fatalf("docs keyword search returned no section hit:\n%s", found)
	}

	missing := captureStdout(t, func() {
		if rc := docsCommand([]string{"no-such-topic-xyz"}); rc != 0 {
			t.Fatalf("docs missing rc = %d, want 0", rc)
		}
	})
	if !strings.Contains(missing, "没有找到") {
		t.Fatalf("docs unknown topic = %q", missing)
	}

	english := captureStdout(t, func() {
		if rc := docsCommand([]string{"--lang", "en", "getting", "started"}); rc != 0 {
			t.Fatalf("docs en section rc = %d, want 0", rc)
		}
	})
	if !strings.Contains(english, "Getting started") || !strings.Contains(english, "Install and run") {
		t.Fatalf("docs en getting started = %q", english)
	}

	after := captureStdout(t, func() {
		if rc := docsCommand([]string{"getting", "started", "--lang", "en"}); rc != 0 {
			t.Fatalf("docs topic-before-flag rc = %d, want 0", rc)
		}
	})
	if !strings.Contains(after, "Getting started") || strings.Contains(after, "没有找到") {
		t.Fatalf("docs topic-before-flag did not select the English section:\n%s", after)
	}

	all := captureStdout(t, func() {
		if rc := docsCommand([]string{"--all"}); rc != 0 {
			t.Fatalf("docs --all rc = %d, want 0", rc)
		}
	})
	if !strings.Contains(all, "# Reasonix CLI 命令参考") {
		t.Fatalf("docs --all does not print the document")
	}
}

func TestDocsCommandRejectsUnknownLanguage(t *testing.T) {
	_, stderr := captureCLIOutput(t, func() {
		if rc := docsCommand([]string{"--lang", "fr"}); rc != 2 {
			t.Fatalf("docs --lang fr rc = %d, want 2", rc)
		}
	})
	if stderr == "" {
		t.Fatal("docs --lang fr wrote no error")
	}
}
