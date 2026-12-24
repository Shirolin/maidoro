//go:build windows

package media

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type winBackend struct {
	mu      sync.Mutex
	jobs    chan smtcJob
	quit    chan struct{}
	running bool
	done    chan struct{}
}

var errBackendClosed = fmt.Errorf("media backend closed")

type smtcJob struct {
	play  bool
	pause bool
	done  chan smtcResult
}

type smtcResult struct {
	state State
	err   error
}

type smtcRuntime struct {
	manager         uintptr
	currentToken    int64
	sessionsToken   int64
	playbackToken   int64
	watchedSession  uintptr
	currentHandler  *eventHandler
	sessionsHandler *eventHandler
	playbackHandler *eventHandler
	sessionEvents   chan struct{}
	playbackEvents  chan struct{}
}

func newPlatformBackend() Backend {
	// Start lazily on first Query/Play/Pause so disabled media sync does not
	// initialize WinRT COM or subscribe OS session callbacks.
	return &winBackend{}
}

func (b *winBackend) ensureStarted() (chan smtcJob, chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.running {
		jobs := make(chan smtcJob)
		quit := make(chan struct{})
		sessionEvents := make(chan struct{}, 1)
		playbackEvents := make(chan struct{}, 1)
		done := make(chan struct{})
		b.jobs = jobs
		b.quit = quit
		b.done = done
		b.running = true
		go b.loop(jobs, quit, sessionEvents, playbackEvents, done)
	}
	return b.jobs, b.quit
}

func (b *winBackend) Close() {
	b.mu.Lock()
	if !b.running {
		b.mu.Unlock()
		return
	}
	quit := b.quit
	done := b.done
	b.running = false
	b.jobs = nil
	b.quit = nil
	b.done = nil
	b.mu.Unlock()

	close(quit)
	<-done
}

func (b *winBackend) isRunning() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.running
}

func (b *winBackend) loop(jobs chan smtcJob, quit chan struct{}, sessionEvents, playbackEvents chan struct{}, done chan struct{}) {
	defer close(done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	_ = roInitialize()
	rt := &smtcRuntime{sessionEvents: sessionEvents, playbackEvents: playbackEvents}
	_ = rt.ensureManager()
	defer rt.close()

	for {
		select {
		case <-quit:
			return
		case <-sessionEvents:
			rt.rebindPlaybackWatch()
		case <-playbackEvents:
			// Playback state changed on the currently watched session; keep the
			// existing subscription intact without churning COM handlers.
		case job := <-jobs:
			var res smtcResult
			switch {
			case job.play:
				res.err = rt.withSessionRetry(func(session uintptr) error { return sessionTry(session, true) }, StatusPlaying)
			case job.pause:
				res.err = rt.withSessionRetry(func(session uintptr) error { return sessionTry(session, false) }, StatusPaused)
			default:
				res.state, res.err = rt.querySession()
			}
			job.done <- res
		}
	}
}

func (b *winBackend) sendJob(job smtcJob) smtcResult {
	jobs, quit := b.ensureStarted()
	select {
	case jobs <- job:
	case <-quit:
		return smtcResult{state: State{Status: StatusUnknown}, err: errBackendClosed}
	}
	select {
	case res := <-job.done:
		return res
	case <-quit:
		return smtcResult{state: State{Status: StatusUnknown}, err: errBackendClosed}
	}
}

func (b *winBackend) Query() (State, error) {
	res := b.sendJob(smtcJob{done: make(chan smtcResult, 1)})
	return res.state, res.err
}

func (b *winBackend) Play() error {
	return b.sendJob(smtcJob{play: true, done: make(chan smtcResult, 1)}).err
}

func (b *winBackend) Pause() error {
	return b.sendJob(smtcJob{pause: true, done: make(chan smtcResult, 1)}).err
}

func (rt *smtcRuntime) ensureManager() error {
	if rt.manager != 0 {
		return nil
	}
	manager, err := requestManager()
	if err != nil {
		return err
	}
	rt.manager = manager
	rt.currentHandler = newEventHandler(iidCurrentSessionChanged, rt.sessionEvents)
	rt.sessionsHandler = newEventHandler(iidSessionsChanged, rt.sessionEvents)
	if tok, err := subscribeManagerEvent(manager, 8, rt.currentHandler.ptr()); err == nil {
		rt.currentToken = tok
	} else {
		rt.currentHandler.release()
		rt.currentHandler = nil
	}
	if tok, err := subscribeManagerEvent(manager, 10, rt.sessionsHandler.ptr()); err == nil {
		rt.sessionsToken = tok
	} else {
		rt.sessionsHandler.release()
		rt.sessionsHandler = nil
	}
	rt.rebindPlaybackWatch()
	return nil
}

func (rt *smtcRuntime) close() {
	rt.unwatchPlayback()
	if rt.manager != 0 {
		if rt.currentToken != 0 {
			_ = unsubscribeManagerEvent(rt.manager, 9, rt.currentToken)
			rt.currentToken = 0
		}
		if rt.sessionsToken != 0 {
			_ = unsubscribeManagerEvent(rt.manager, 11, rt.sessionsToken)
			rt.sessionsToken = 0
		}
		release(rt.manager)
		rt.manager = 0
	}
	if rt.currentHandler != nil {
		rt.currentHandler.release()
		rt.currentHandler = nil
	}
	if rt.sessionsHandler != nil {
		rt.sessionsHandler.release()
		rt.sessionsHandler = nil
	}
}

func (rt *smtcRuntime) querySession() (State, error) {
	if err := rt.ensureManager(); err != nil {
		return State{Status: StatusUnknown}, err
	}
	st := State{Status: StatusUnknown}
	err := rt.withSession(func(session uintptr) error {
		st.Available = true
		if app, err := sessionAppID(session); err == nil {
			st.AppID = app
		}
		status, err := sessionPlaybackStatus(session)
		if err != nil {
			return err
		}
		st.Status = status
		playOK, pauseOK, _ := sessionControls(session)
		st.CanPlay = playOK
		st.CanPause = pauseOK
		return nil
	})
	if err != nil {
		if err == errNoSession {
			return State{Available: true, Status: StatusStopped}, nil
		}
		// Manager may have gone stale; drop it so the next call re-requests.
		rt.close()
		return State{Status: StatusUnknown}, err
	}
	return st, nil
}

func (rt *smtcRuntime) withSession(fn func(session uintptr) error) error {
	if err := rt.ensureManager(); err != nil {
		return err
	}
	session, err := pickSession(rt.manager)
	if err != nil {
		return err
	}
	if session == 0 {
		return errNoSession
	}
	defer release(session)
	return fn(session)
}

func (rt *smtcRuntime) withSessionRetry(fn func(session uintptr) error, want PlaybackStatus) error {
	var last error
	for i := 0; i < 3; i++ {
		last = rt.withSession(fn)
		if last != nil {
			time.Sleep(80 * time.Millisecond)
			continue
		}
		st, err := rt.querySession()
		if err == nil && (st.Status == want || (st.Status == StatusStopped && want == StatusPaused)) {
			return nil
		}
		time.Sleep(80 * time.Millisecond)
	}
	if last != nil {
		return last
	}
	st, err := rt.querySession()
	if err != nil {
		return err
	}
	if st.Status != want && !(want == StatusPaused && st.Status == StatusStopped) {
		return fmt.Errorf("media status %s, want %s", st.Status, want)
	}
	return nil
}

func (rt *smtcRuntime) rebindPlaybackWatch() {
	if rt.manager == 0 {
		return
	}
	session, err := pickSession(rt.manager)
	if err != nil || session == 0 {
		rt.unwatchPlayback()
		return
	}
	if rt.watchedSession == session && rt.playbackHandler != nil {
		release(session)
		return
	}
	rt.unwatchPlayback()
	h := newEventHandler(iidPlaybackInfoChanged, rt.playbackEvents)
	token, err := subscribeSessionEvent(session, 27, h.ptr())
	if err != nil {
		h.release()
		release(session)
		return
	}
	rt.playbackHandler = h
	rt.watchedSession = session
	rt.playbackToken = token
}

func (rt *smtcRuntime) unwatchPlayback() {
	if rt.watchedSession != 0 {
		if rt.playbackToken != 0 {
			_ = unsubscribeSessionEvent(rt.watchedSession, 28, rt.playbackToken)
		}
		release(rt.watchedSession)
		rt.watchedSession = 0
		rt.playbackToken = 0
	}
	if rt.playbackHandler != nil {
		rt.playbackHandler.release()
		rt.playbackHandler = nil
	}
}

func subscribeManagerEvent(manager uintptr, slot int, handler uintptr) (int64, error) {
	var token int64
	hr := syscallN(vtable(manager)[slot], manager, handler, uintptr(unsafe.Pointer(&token)))
	if hr != 0 {
		return 0, fmt.Errorf("subscribe manager event: 0x%x", hr)
	}
	return token, nil
}

func unsubscribeManagerEvent(manager uintptr, slot int, token int64) error {
	hr := syscallN(vtable(manager)[slot], manager, uintptr(token))
	if hr != 0 {
		return fmt.Errorf("unsubscribe manager event: 0x%x", hr)
	}
	return nil
}

func subscribeSessionEvent(session uintptr, slot int, handler uintptr) (int64, error) {
	var token int64
	hr := syscallN(vtable(session)[slot], session, handler, uintptr(unsafe.Pointer(&token)))
	if hr != 0 {
		return 0, fmt.Errorf("subscribe session event: 0x%x", hr)
	}
	return token, nil
}

func unsubscribeSessionEvent(session uintptr, slot int, token int64) error {
	hr := syscallN(vtable(session)[slot], session, uintptr(token))
	if hr != 0 {
		return fmt.Errorf("unsubscribe session event: 0x%x", hr)
	}
	return nil
}

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	iidManagerStatics = guid{0x2050c4ee, 0x11a0, 0x57de, [8]byte{0xae, 0xd7, 0xc9, 0x7c, 0x70, 0x33, 0x82, 0x45}}
	iidAsyncInfo      = guid{0x00000036, 0x0000, 0x0000, [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidPlaybackInfo   = guid{0x94b4b6cf, 0xe8ba, 0x51ad, [8]byte{0x87, 0xa7, 0xc1, 0x0a, 0xde, 0x10, 0x61, 0x27}}
	iidPlaybackCtrls  = guid{0x6501a3e6, 0xbc7a, 0x503a, [8]byte{0xbb, 0x1b, 0x68, 0xf1, 0x58, 0xf3, 0xfb, 0x03}}

	combase                    = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize           = combase.NewProc("RoInitialize")
	procRoGetActivationFactory = combase.NewProc("RoGetActivationFactory")
	procWindowsCreateString    = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString    = combase.NewProc("WindowsDeleteString")
	procWindowsGetStringRawBuf = combase.NewProc("WindowsGetStringRawBuffer")
)

func roInitialize() error {
	hr, _, _ := procRoInitialize.Call(1) // RO_INIT_MULTITHREADED
	if hr != 0 && hr != 1 && hr != 0x80010106 { // S_OK, S_FALSE, RPC_E_CHANGED_MODE
		return fmt.Errorf("RoInitialize: 0x%x", hr)
	}
	return nil
}

var errNoSession = fmt.Errorf("no media session")

func pickSession(manager uintptr) (uintptr, error) {
	current, err := managerCurrentSession(manager)
	if err != nil {
		return 0, err
	}
	sessions, err := managerSessions(manager)
	if err != nil {
		return current, nil
	}
	defer release(sessions)

	var size uint32
	if hr := syscallN(vtable(sessions)[7], sessions, uintptr(unsafe.Pointer(&size))); hr != 0 {
		return current, nil
	}

	var playing uintptr
	var paused uintptr
	for i := uint32(0); i < size; i++ {
		var session uintptr
		if hr := syscallN(vtable(sessions)[6], sessions, uintptr(i), uintptr(unsafe.Pointer(&session))); hr != 0 || session == 0 {
			continue
		}
		status, statusErr := sessionPlaybackStatus(session)
		if statusErr != nil {
			release(session)
			continue
		}
		switch status {
		case StatusPlaying:
			if playing == 0 {
				playing = session
			} else {
				release(session)
			}
		case StatusPaused:
			if paused == 0 {
				paused = session
			} else {
				release(session)
			}
		default:
			release(session)
		}
	}

	chosen := current
	switch {
	case playing != 0:
		chosen = playing
	case current != 0:
		chosen = current
	case paused != 0:
		chosen = paused
	}
	if playing != 0 && playing != chosen {
		release(playing)
	}
	if paused != 0 && paused != chosen {
		release(paused)
	}
	if current != 0 && current != chosen {
		release(current)
	}
	return chosen, nil
}

func managerSessions(manager uintptr) (uintptr, error) {
	var view uintptr
	hr := syscallN(vtable(manager)[7], manager, uintptr(unsafe.Pointer(&view)))
	if hr != 0 || view == 0 {
		return 0, fmt.Errorf("GetSessions: 0x%x", hr)
	}
	return view, nil
}

func requestManager() (uintptr, error) {
	className, err := hstring("Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager")
	if err != nil {
		return 0, err
	}
	defer deleteHString(className)

	var factory uintptr
	hr, _, _ := procRoGetActivationFactory.Call(className, uintptr(unsafe.Pointer(&iidManagerStatics)), uintptr(unsafe.Pointer(&factory)))
	if hr != 0 || factory == 0 {
		return 0, fmt.Errorf("RoGetActivationFactory: 0x%x", hr)
	}
	defer release(factory)

	var op uintptr
	hr = syscallN(vtable(factory)[6], factory, uintptr(unsafe.Pointer(&op)))
	if hr != 0 || op == 0 {
		return 0, fmt.Errorf("RequestAsync: 0x%x", hr)
	}
	defer release(op)
	if err := waitAsync(op); err != nil {
		return 0, err
	}
	var manager uintptr
	hr = syscallN(vtable(op)[8], op, uintptr(unsafe.Pointer(&manager)))
	if hr != 0 || manager == 0 {
		return 0, fmt.Errorf("GetResults manager: 0x%x", hr)
	}
	return manager, nil
}

func managerCurrentSession(manager uintptr) (uintptr, error) {
	var session uintptr
	hr := syscallN(vtable(manager)[6], manager, uintptr(unsafe.Pointer(&session)))
	if hr != 0 {
		return 0, fmt.Errorf("GetCurrentSession: 0x%x", hr)
	}
	return session, nil
}

func sessionAppID(session uintptr) (string, error) {
	var hs uintptr
	hr := syscallN(vtable(session)[6], session, uintptr(unsafe.Pointer(&hs)))
	if hr != 0 {
		return "", fmt.Errorf("GetSourceAppUserModelId: 0x%x", hr)
	}
	defer deleteHString(hs)
	return hstringToString(hs), nil
}

func sessionPlaybackInfo(session uintptr) (uintptr, error) {
	var info uintptr
	hr := syscallN(vtable(session)[9], session, uintptr(unsafe.Pointer(&info)))
	if hr != 0 || info == 0 {
		return 0, fmt.Errorf("GetPlaybackInfo: 0x%x", hr)
	}
	var typed uintptr
	if err := queryInterface(info, &iidPlaybackInfo, &typed); err != nil {
		return info, nil
	}
	release(info)
	return typed, nil
}

func sessionPlaybackStatus(session uintptr) (PlaybackStatus, error) {
	info, err := sessionPlaybackInfo(session)
	if err != nil {
		return StatusUnknown, err
	}
	defer release(info)
	var status int32
	hr := syscallN(vtable(info)[7], info, uintptr(unsafe.Pointer(&status)))
	if hr != 0 {
		return StatusUnknown, fmt.Errorf("PlaybackStatus: 0x%x", hr)
	}
	switch status {
	case 4:
		return StatusPlaying, nil
	case 5:
		return StatusPaused, nil
	case 3, 0:
		return StatusStopped, nil
	case 1, 2:
		return StatusPaused, nil
	default:
		return StatusUnknown, nil
	}
}

func sessionControls(session uintptr) (canPlay, canPause bool, err error) {
	info, err := sessionPlaybackInfo(session)
	if err != nil {
		return false, false, err
	}
	defer release(info)
	var controls uintptr
	hr := syscallN(vtable(info)[6], info, uintptr(unsafe.Pointer(&controls)))
	if hr != 0 || controls == 0 {
		return true, true, nil
	}
	defer release(controls)
	var typed uintptr
	if qiErr := queryInterface(controls, &iidPlaybackCtrls, &typed); qiErr != nil {
		typed = controls
	} else {
		defer release(typed)
	}
	var playVal, pauseVal byte
	playHR := syscallN(vtable(typed)[6], typed, uintptr(unsafe.Pointer(&playVal)))
	pauseHR := syscallN(vtable(typed)[7], typed, uintptr(unsafe.Pointer(&pauseVal)))
	if playHR != 0 || pauseHR != 0 {
		return true, true, nil
	}
	return playVal != 0, pauseVal != 0, nil
}

func sessionTry(session uintptr, play bool) error {
	// Read the advertised controls for diagnostics, but still issue TryPlay/TryPause.
	// Some players briefly report the opposite flag around state transitions.
	_, _, _ = sessionControls(session)
	slot := 11 // TryPauseAsync
	if play {
		slot = 10 // TryPlayAsync
	}
	var op uintptr
	hr := syscallN(vtable(session)[slot], session, uintptr(unsafe.Pointer(&op)))
	if hr != 0 || op == 0 {
		return fmt.Errorf("TryPlay/PauseAsync: 0x%x", hr)
	}
	defer release(op)
	if err := waitAsync(op); err != nil {
		return err
	}
	var okByte byte
	hr = syscallN(vtable(op)[8], op, uintptr(unsafe.Pointer(&okByte)))
	if hr != 0 {
		return fmt.Errorf("GetResults bool: 0x%x", hr)
	}
	if okByte == 0 {
		return fmt.Errorf("player rejected play/pause request")
	}
	return nil
}

func waitAsync(op uintptr) error {
	var info uintptr
	if err := queryInterface(op, &iidAsyncInfo, &info); err != nil {
		return err
	}
	defer release(info)
	for i := 0; i < 200; i++ {
		var status int32
		hr := syscallN(vtable(info)[7], info, uintptr(unsafe.Pointer(&status)))
		if hr != 0 {
			return fmt.Errorf("IAsyncInfo.Status: 0x%x", hr)
		}
		switch status {
		case 1:
			return nil
		case 2:
			return fmt.Errorf("async canceled")
		case 3:
			return fmt.Errorf("async error")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("async timeout")
}

func queryInterface(obj uintptr, iid *guid, out *uintptr) error {
	hr := syscallN(vtable(obj)[0], obj, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(out)))
	if hr != 0 || *out == 0 {
		return fmt.Errorf("QueryInterface: 0x%x", hr)
	}
	return nil
}

func vtable(obj uintptr) *[32]uintptr {
	return *(**[32]uintptr)(unsafe.Pointer(obj))
}

func release(obj uintptr) {
	if obj != 0 {
		_ = syscallN(vtable(obj)[2], obj)
	}
}

func syscallN(fn uintptr, args ...uintptr) uintptr {
	hr, _, _ := syscall.SyscallN(fn, args...)
	return hr
}

func hstring(s string) (uintptr, error) {
	u16, err := windows.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var hs uintptr
	hr, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&hs)))
	if hr != 0 {
		return 0, fmt.Errorf("WindowsCreateString: 0x%x", hr)
	}
	return hs, nil
}

func deleteHString(hs uintptr) {
	if hs != 0 {
		_, _, _ = procWindowsDeleteString.Call(hs)
	}
}

func hstringToString(hs uintptr) string {
	if hs == 0 {
		return ""
	}
	var n uint32
	ptr, _, _ := procWindowsGetStringRawBuf.Call(hs, uintptr(unsafe.Pointer(&n)))
	if ptr == 0 || n == 0 {
		return ""
	}
	return windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), n))
}
