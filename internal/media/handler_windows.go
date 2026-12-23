//go:build windows

package media

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	iidIUnknown     = guid{0x00000000, 0x0000, 0x0000, [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIAgileObject = guid{0x94ea2b94, 0xe9cc, 0x49e0, [8]byte{0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}}

	iidCurrentSessionChanged = guid{0x228bd0ed, 0x1fa2, 0x5e9b, [8]byte{0xa6, 0xec, 0x42, 0x56, 0x61, 0x73, 0x10, 0x3b}}
	iidSessionsChanged       = guid{0x2e2a8630, 0xdc8c, 0x530a, [8]byte{0x97, 0x46, 0xbc, 0x98, 0x4d, 0x4b, 0x02, 0x9e}}
	iidPlaybackInfoChanged   = guid{0x2bdf1426, 0xd41f, 0x5896, [8]byte{0x89, 0x7f, 0xef, 0xc0, 0xb0, 0xfa, 0x73, 0x92}}

	handlerVtbl = eventHandlerVtbl{
		queryInterface: syscall.NewCallback(eventHandlerQI),
		addRef:         syscall.NewCallback(eventHandlerAddRef),
		release:        syscall.NewCallback(eventHandlerRelease),
		invoke:         syscall.NewCallback(eventHandlerInvoke),
	}

	// activeHandlers pins and retains every live COM callback handler until its
	// COM reference count (Go owner ref + WinRT refs) drops to zero.
	activeHandlersMu sync.Mutex
	activeHandlers   = make(map[*eventHandler]*runtime.Pinner)
)

type eventHandlerVtbl struct {
	queryInterface uintptr
	addRef         uintptr
	release        uintptr
	invoke         uintptr
}

type eventHandler struct {
	vtbl   *eventHandlerVtbl
	refs   atomic.Int32
	iid    guid
	notify chan struct{}
}

func newEventHandler(iid guid, notify chan struct{}) *eventHandler {
	h := &eventHandler{vtbl: &handlerVtbl, iid: iid, notify: notify}
	h.refs.Store(1)
	p := new(runtime.Pinner)
	p.Pin(h)
	activeHandlersMu.Lock()
	activeHandlers[h] = p
	activeHandlersMu.Unlock()
	return h
}

func (h *eventHandler) release() {
	if h == nil {
		return
	}
	_ = eventHandlerRelease(h.ptr())
}

func activeHandlerCount() int {
	activeHandlersMu.Lock()
	defer activeHandlersMu.Unlock()
	return len(activeHandlers)
}

func guidEqual(a, b guid) bool {
	return a == b
}

func eventHandlerQI(this uintptr, riid uintptr, out uintptr) uintptr {
	h := (*eventHandler)(unsafe.Pointer(this))
	if out == 0 || riid == 0 {
		return 0x80004003 // E_POINTER
	}
	asked := *(*guid)(unsafe.Pointer(riid))
	if guidEqual(asked, iidIUnknown) || guidEqual(asked, iidIAgileObject) || guidEqual(asked, h.iid) {
		*(*uintptr)(unsafe.Pointer(out)) = this
		h.refs.Add(1)
		return 0
	}
	*(*uintptr)(unsafe.Pointer(out)) = 0
	return 0x80004002 // E_NOINTERFACE
}

func eventHandlerAddRef(this uintptr) uintptr {
	h := (*eventHandler)(unsafe.Pointer(this))
	return uintptr(h.refs.Add(1))
}

func eventHandlerRelease(this uintptr) uintptr {
	h := (*eventHandler)(unsafe.Pointer(this))
	n := h.refs.Add(-1)
	if n == 0 {
		activeHandlersMu.Lock()
		if p, ok := activeHandlers[h]; ok {
			delete(activeHandlers, h)
			p.Unpin()
		}
		activeHandlersMu.Unlock()
	}
	return uintptr(n)
}

func eventHandlerInvoke(this uintptr, sender uintptr, args uintptr) uintptr {
	h := (*eventHandler)(unsafe.Pointer(this))
	if h.notify != nil {
		select {
		case h.notify <- struct{}{}:
		default:
		}
	}
	return 0
}

func (h *eventHandler) ptr() uintptr {
	return uintptr(unsafe.Pointer(h))
}
