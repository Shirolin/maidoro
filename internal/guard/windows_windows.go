//go:build windows

package guard

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	dwmapi                       = windows.NewLazySystemDLL("dwmapi.dll")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procDwmGetWindowAttribute    = dwmapi.NewProc("DwmGetWindowAttribute")
)

const dwmwaCloaked = 14

type winRect struct {
	Left, Top, Right, Bottom int32
}

type windowsProvider struct{}

// NewPlatformProvider returns the native Windows foreground/visible window provider.
func NewPlatformProvider() WindowProvider {
	return windowsProvider{}
}

func (windowsProvider) Foreground() (WindowInfo, error) {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return WindowInfo{}, nil
	}
	return inspectHWND(hwnd), nil
}

type enumWindowsState struct {
	seen map[string]struct{}
	list []WindowInfo
}

var (
	enumWindowsMu    sync.Mutex
	enumWindowsOnce  sync.Once
	enumWindowsCB    uintptr
	enumWindowsCur   *enumWindowsState
)

func getEnumWindowsCallback() uintptr {
	enumWindowsOnce.Do(func() {
		enumWindowsCB = syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
			st := enumWindowsCur
			if st == nil {
				return 0
			}
			vis, _, _ := procIsWindowVisible.Call(hwnd)
			if vis == 0 {
				return 1
			}
			if isWindowCloaked(hwnd) || isZeroSizedWindow(hwnd) {
				return 1
			}
			info := inspectHWND(hwnd)
			if info.ProcessName == "" || info.Title == "" {
				return 1
			}
			stem := normalizeProcStem(info.ProcessName)
			if stem == "" || stem == "maidoro" {
				return 1
			}
			// Skip common OS desktop shell windows.
			if stem == "explorer" && (info.Title == "Program Manager" || info.Title == "Windows Input Experience") {
				return 1
			}
			if stem == "textinputhost" || stem == "applicationframehost" && info.Title == "" {
				return 1
			}
			key := strings.ToLower(info.ProcessName) + "\x00" + strings.ToLower(info.Title)
			if _, dup := st.seen[key]; dup {
				return 1
			}
			st.seen[key] = struct{}{}
			st.list = append(st.list, info)
			return 1
		})
	})
	return enumWindowsCB
}

func (windowsProvider) ListVisible() ([]WindowInfo, error) {
	st := &enumWindowsState{seen: make(map[string]struct{})}
	cb := getEnumWindowsCallback()

	enumWindowsMu.Lock()
	enumWindowsCur = st
	_, _, _ = procEnumWindows.Call(cb, 0)
	enumWindowsCur = nil
	enumWindowsMu.Unlock()

	list := st.list
	sort.Slice(list, func(i, j int) bool {
		if list[i].ProcessName != list[j].ProcessName {
			return list[i].ProcessName < list[j].ProcessName
		}
		return list[i].Title < list[j].Title
	})
	if list == nil {
		list = []WindowInfo{}
	}
	return list, nil
}

func inspectHWND(hwnd uintptr) WindowInfo {
	title := readWindowTitle(hwnd)
	var pid uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return WindowInfo{Title: title}
	}
	procName := readProcessBaseName(pid)
	return WindowInfo{
		ProcessName: procName,
		Title:       title,
	}
}

func readWindowTitle(hwnd uintptr) string {
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if length == 0 {
		return ""
	}
	if length > 512 {
		length = 512
	}
	buf := make([]uint16, length+1)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(buf[:n]))
}

func readProcessBaseName(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil || size == 0 {
		return ""
	}
	fullPath := windows.UTF16ToString(buf[:size])
	return strings.ToLower(filepath.Base(fullPath))
}

func isWindowCloaked(hwnd uintptr) bool {
	var cloaked uint32
	hr, _, _ := procDwmGetWindowAttribute.Call(
		hwnd,
		dwmwaCloaked,
		uintptr(unsafe.Pointer(&cloaked)),
		unsafe.Sizeof(cloaked),
	)
	return hr == 0 && cloaked != 0
}

func isZeroSizedWindow(hwnd uintptr) bool {
	var r winRect
	ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	if ok == 0 {
		return false
	}
	return (r.Right-r.Left) <= 0 || (r.Bottom-r.Top) <= 0
}
