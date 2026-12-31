package serve

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"reasonix/internal/session/control"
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
