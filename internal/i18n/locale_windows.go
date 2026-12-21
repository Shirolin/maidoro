//go:build windows

package i18n

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procGetUserDefaultLocaleName = kernel32.NewProc("GetUserDefaultLocaleName")
)

// DetectSystemLocale queries the Windows user default locale name (BCP-47)
// and maps it to one of Maidoro's supported locales.
func DetectSystemLocale() string {
	if err := procGetUserDefaultLocaleName.Find(); err == nil {
		var buf [85]uint16 // LOCALE_NAME_MAX_LENGTH = 85
		r1, _, _ := procGetUserDefaultLocaleName.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
		)
		if r1 > 0 {
			return MatchLocale(syscall.UTF16ToString(buf[:r1]))
		}
	}
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(env); v != "" {
			return MatchLocale(v)
		}
	}
	return En
}
