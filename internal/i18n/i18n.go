package i18n

import (
	"fmt"
	"strings"
)

const (
	System = "system"
	En     = "en"
	ZhCN   = "zh-CN"
	ZhTW   = "zh-TW"
	Ja     = "ja"
	Ko     = "ko"
)

// SupportedLocales lists all concrete locales supported by Maidoro.
var SupportedLocales = []string{En, ZhCN, ZhTW, Ja, Ko}

// NormalizeSetting validates a persisted language setting ("system" or one of SupportedLocales).
func NormalizeSetting(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, System) {
		return System
	}
	for _, loc := range SupportedLocales {
		if strings.EqualFold(s, loc) {
			return loc
		}
	}
	return MatchLocale(s)
}

// Resolve turns a persisted language setting ("system" or explicit locale) into a concrete locale.
func Resolve(setting string) string {
	norm := NormalizeSetting(setting)
	if norm == System {
		return DetectSystemLocale()
	}
	return norm
}

// MatchLocale maps an arbitrary BCP-47 / POSIX locale tag (e.g. "zh_HK.UTF-8", "ja-JP", "en-US")
// to one of the 5 supported locales, defaulting to English.
func MatchLocale(tag string) string {
	s := strings.TrimSpace(tag)
	if s == "" {
		return En
	}
	// Strip POSIX encoding/modifier suffixes (e.g. ".UTF-8", "@euro").
	if idx := strings.IndexAny(s, ".@"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.ToLower(strings.ReplaceAll(s, "_", "-"))

	switch {
	case strings.HasPrefix(s, "zh"):
		if strings.Contains(s, "hant") ||
			strings.Contains(s, "-tw") ||
			strings.Contains(s, "-hk") ||
			strings.Contains(s, "-mo") {
			return ZhTW
		}
		return ZhCN
	case strings.HasPrefix(s, "ja"):
		return Ja
	case strings.HasPrefix(s, "ko"):
		return Ko
	case strings.HasPrefix(s, "en"):
		return En
	default:
		return En
	}
}

// T looks up key in the given concrete locale (falling back to English, then key itself)
// and formats it with args when provided.
func T(locale, key string, args ...any) string {
	loc := Resolve(locale)
	msg := ""
	if dict, ok := catalog[loc]; ok {
		msg = dict[key]
	}
	if msg == "" {
		msg = catalog[En][key]
	}
	if msg == "" {
		msg = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(msg, args...)
	}
	return msg
}

// BondTitle returns the localized companion bond title for level 1..5.
func BondTitle(locale string, level int) string {
	if level < 1 {
		level = 1
	}
	if level > 5 {
		level = 5
	}
	return T(locale, fmt.Sprintf("bond.title.%d", level))
}

// AchievementTitle returns the localized title for a built-in achievement id.
func AchievementTitle(locale, id string) string {
	return T(locale, "achievement.title."+id)
}
