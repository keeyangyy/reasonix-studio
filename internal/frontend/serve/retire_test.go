package serve

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"reasonix/internal/session/control"
	"reasonix/internal/tools/jobs"
)

// blockingCloseController holds Close until released, so a switch can see the
// old controller retiring off the switch path and waitRetired waiting on it.
type blockingCloseController struct {
	*control.Controller
	started chan struct{}
	release chan struct{}
	closed  atomic.Bool
}

func (c *blockingCloseController) Close() {
	close(c.started)
	<-c.release
	c.closed.Store(true)
	c.Controller.Close()
}

func TestSwitchModelRetiresTheOldControllerInTheBackground(t *testing.T) {
	bc := NewBroadcaster()
	old := &blockingCloseController{
		Controller: control.New(control.Options{Sink: bc}),
		started:    make(chan struct{}),
		release:    make(chan struct{}),
	}
	s := &Server{ctrl: old, bc: bc}
	built := control.New(control.Options{Sink: bc})
	s.buildController = func(context.Context, string) (*control.Controller, error) { return built, nil }

	done := make(chan error, 1)
	go func() { done <- s.switchModel(context.Background(), "next-model") }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("switchModel: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("switchModel waited for the old controller to finish closing")
	}
	select {
	case <-old.started:
	case <-time.After(time.Second):
		t.Fatal("the old controller was never asked to close")
	}
	if old.closed.Load() {
		t.Fatal("the old controller closed before the test released it")
	}
	waited := make(chan struct{})
	go func() { s.waitRetired(); close(waited) }()
	select {
	case <-waited:
		t.Fatal("waitRetired returned while the old controller was still closing")
	case <-time.After(100 * time.Millisecond):
	}
	close(old.release)
	select {
	case <-waited:
	case <-time.After(2 * time.Second):
		t.Fatal("waitRetired did not return after the old controller closed")
	}
	if !old.closed.Load() {
		t.Fatal("the old controller never finished closing")
	}
	if s.ctl() != built {
		t.Fatal("switchModel did not publish the freshly built controller")
	}
}

// Production switches share the outgoing job manager, so they take the
// handoff branch: TakeOverJobs stays synchronous while the rest of the old
// controller's teardown runs in the background and waitRetired drains it.
func TestSwitchModelRetiresAHandedOffControllerInTheBackground(t *testing.T) {
	bc := NewBroadcaster()
	mgr := jobs.NewManager(bc)
	cleanupStarted := make(chan struct{})
	releaseCleanup := make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(releaseCleanup) })
	t.Cleanup(releaseOnce)
	old := control.New(control.Options{Sink: bc, Jobs: mgr, Cleanup: func() {
		close(cleanupStarted)
		<-releaseCleanup
	}})
	replacement := control.New(control.Options{Sink: bc, Jobs: mgr})
	s := &Server{ctrl: old, bc: bc}
	s.buildController = func(context.Context, string) (*control.Controller, error) { return replacement, nil }

	done := make(chan error, 1)
	go func() { done <- s.switchModel(context.Background(), "next-model") }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("switchModel: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("switchModel waited for the handed-off controller to finish tearing down")
	}
	select {
	case <-cleanupStarted:
	case <-time.After(time.Second):
		t.Fatal("the handed-off controller was never torn down")
	}
	waited := make(chan struct{})
	go func() { s.waitRetired(); close(waited) }()
	select {
	case <-waited:
		t.Fatal("waitRetired returned while the handed-off controller was still tearing down")
	case <-time.After(100 * time.Millisecond):
	}
	releaseOnce()
	select {
	case <-waited:
	case <-time.After(2 * time.Second):
		t.Fatal("waitRetired did not return after the handed-off controller finished")
	}
	if s.ctl() != replacement {
		t.Fatal("switchModel did not publish the freshly built controller")
	}
}
