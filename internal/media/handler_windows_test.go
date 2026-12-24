//go:build windows

package media

import (
	"runtime"
	"testing"
)

func TestEventHandlerPinnedUntilFinalRelease(t *testing.T) {
	before := activeHandlerCount()
	ch := make(chan struct{}, 1)
	h := newEventHandler(iidPlaybackInfoChanged, ch)
	if got := activeHandlerCount(); got != before+1 {
		t.Fatalf("activeHandlerCount = %d, want %d", got, before+1)
	}

	// Simulate WinRT taking a reference via AddRef before Go releases its owner ref.
	if refs := eventHandlerAddRef(h.ptr()); refs != 2 {
		t.Fatalf("AddRef refs = %d, want 2", refs)
	}
	h.release()
	runtime.GC()
	if got := activeHandlerCount(); got != before+1 {
		t.Fatalf("handler must remain pinned while WinRT holds a ref, count=%d", got)
	}

	// Callback must still be safe to invoke while WinRT holds its ref.
	eventHandlerInvoke(h.ptr(), 0, 0)
	select {
	case <-ch:
	default:
		t.Fatal("expected callback notification while WinRT ref is alive")
	}

	// Final WinRT Release drops refs to 0 and unpins the handler.
	if refs := eventHandlerRelease(h.ptr()); refs != 0 {
		t.Fatalf("final Release refs = %d, want 0", refs)
	}
	if got := activeHandlerCount(); got != before {
		t.Fatalf("activeHandlerCount after final release = %d, want %d", got, before)
	}
}

func TestWinBackendLazyStartAndClose(t *testing.T) {
	b := newPlatformBackend().(*winBackend)
	if b.isRunning() {
		t.Fatal("platform backend must not start COM loop before first use")
	}
	// Close on an unstarted backend must be a safe no-op.
	b.Close()
	if b.isRunning() {
		t.Fatal("backend should remain stopped after Close")
	}
}
