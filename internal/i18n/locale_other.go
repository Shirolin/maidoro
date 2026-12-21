//go:build !windows

package i18n

import "os"

// DetectSystemLocale reads standard POSIX locale environment variables
// and maps them to one of Maidoro's supported locales.
func DetectSystemLocale() string {
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(env); v != "" {
			return MatchLocale(v)
		}
	}
	return En
}
