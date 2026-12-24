//go:build windows

package guard

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wtsCurrentServerHandle = 0
	wtsCurrentSession      = ^uint32(0) // WTS_CURRENT_SESSION
	wtsSessionInfoEx       = 25
	desktopSwitchDesktop   = 0x0100
	// Windows 8+ : 0 = locked, 1 = unlocked. Windows 7 inverted these values;
	// Maidoro targets Windows 10/11.
	wtsSessionStateLock = 0
)

var (
	wtsapi32                        = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSQuerySessionInformationW = wtsapi32.NewProc("WTSQuerySessionInformationW")
	procWTSFreeMemory               = wtsapi32.NewProc("WTSFreeMemory")
	procOpenInputDesktop            = user32.NewProc("OpenInputDesktop")
	procCloseDesktop                = user32.NewProc("CloseDesktop")
)

type wtsinfoexLevel1 struct {
	SessionID               uint32
	SessionState            int32
	SessionFlags            int32
	WinStationName          [33]uint16
	UserName                [21]uint16
	DomainName              [18]uint16
	_pad                    [4]byte
	LogonTime               int64
	ConnectTime             int64
	DisconnectTime          int64
	LastInputTime           int64
	CurrentTime             int64
	IncomingBytes           uint32
	OutgoingBytes           uint32
	IncomingFrames          uint32
	OutgoingFrames          uint32
	IncomingCompressedBytes uint32
	OutgoingCompressedBytes uint32
}

type wtsinfoex struct {
	Level uint32
	_     uint32
	Data  wtsinfoexLevel1
}

// SessionLocked reports whether the current Windows session is locked.
// Event notifications remain the primary signal; this poll catches missed
// lock events and the case where the app starts already locked.
func SessionLocked() bool {
	if locked, ok := querySessionLocked(); ok {
		return locked
	}
	return inputDesktopLocked()
}

func querySessionLocked() (bool, bool) {
	var buf uintptr
	var bytes uint32
	r, _, _ := procWTSQuerySessionInformationW.Call(
		wtsCurrentServerHandle,
		uintptr(wtsCurrentSession),
		wtsSessionInfoEx,
		uintptr(unsafe.Pointer(&buf)),
		uintptr(unsafe.Pointer(&bytes)),
	)
	if r == 0 || buf == 0 {
		return false, false
	}
	defer procWTSFreeMemory.Call(buf)
	info := (*wtsinfoex)(unsafe.Pointer(buf))
	if info.Level != 1 {
		return false, false
	}
	return info.Data.SessionFlags == wtsSessionStateLock, true
}

func inputDesktopLocked() bool {
	h, _, _ := procOpenInputDesktop.Call(0, 0, desktopSwitchDesktop)
	if h == 0 {
		return true
	}
	procCloseDesktop.Call(h)
	return false
}
