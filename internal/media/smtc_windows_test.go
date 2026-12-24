//go:build windows

package media

import (
	"runtime"
	"testing"
)

func TestSMTCQueryDoesNotPanic(t *testing.T) {
	b := newPlatformBackend().(*winBackend)
	defer b.Close()
	st, err := b.Query()
	if err != nil {
		t.Fatalf("SMTC Query: %v", err)
	}
	if st.Status == "" {
		t.Fatal("expected a playback status")
	}
	t.Logf("SMTC available=%v app=%q status=%s canPlay=%v canPause=%v", st.Available, st.AppID, st.Status, st.CanPlay, st.CanPause)
}

func TestSMTCCachedQueryStable(t *testing.T) {
	b := newPlatformBackend().(*winBackend)
	defer b.Close()
	first, err := b.Query()
	if err != nil {
		t.Fatalf("first query: %v", err)
	}
	second, err := b.Query()
	if err != nil {
		t.Fatalf("second query: %v", err)
	}
	if first.AppID != second.AppID {
		t.Fatalf("cached manager query drifted: %q vs %q", first.AppID, second.AppID)
	}
}

func TestSMTCEventSubscribeSucceeds(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := roInitialize(); err != nil {
		t.Fatalf("roInitialize: %v", err)
	}
	before := activeHandlerCount()
	rt := &smtcRuntime{
		sessionEvents:  make(chan struct{}, 1),
		playbackEvents: make(chan struct{}, 1),
	}
	if err := rt.ensureManager(); err != nil {
		t.Fatalf("ensureManager: %v", err)
	}
	if rt.manager == 0 {
		t.Fatal("expected cached manager")
	}
	if rt.currentToken == 0 || rt.sessionsToken == 0 {
		t.Fatalf("manager events not subscribed: current=%d sessions=%d", rt.currentToken, rt.sessionsToken)
	}
	if rt.watchedSession != 0 && rt.playbackToken == 0 {
		t.Fatal("playback event not subscribed on watched session")
	}
	t.Logf("subscribed current=%d sessions=%d playback=%d watched=%v", rt.currentToken, rt.sessionsToken, rt.playbackToken, rt.watchedSession != 0)
	rt.close()
	if got := activeHandlerCount(); got != before {
		t.Fatalf("COM event handlers leaked after close: got=%d want=%d", got, before)
	}
}
