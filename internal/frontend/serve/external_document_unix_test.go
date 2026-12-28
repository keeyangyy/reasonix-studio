//go:build unix

package serve

import (
	"net/http"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A FIFO named like a document must be refused by its metadata: opening it
// would wait for a writer and hold the request open.
func TestExternalFileRefusesAFifoWithoutWaitingForAWriter(t *testing.T) {
	f := newDocumentFixture(t, true)
	path := filepath.Join(f.other, "notes", "pipe.md")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	type answer struct {
		code int
		resp externalFileResp
	}
	done := make(chan answer, 1)
	go func() {
		code, resp := getExternalFile(f, path)
		done <- answer{code, resp}
	}()
	select {
	case got := <-done:
		if got.code != http.StatusBadRequest || got.resp.Code != "workspace.file_unreadable" {
			t.Fatalf("status %d code %q, want 400 workspace.file_unreadable", got.code, got.resp.Code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("opening a fifo blocked the request")
	}
}
