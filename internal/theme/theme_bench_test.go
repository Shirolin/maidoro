package theme

import (
	"testing"

	"maidoro/internal/assets"
)

func BenchmarkManagerGetForLocale(b *testing.B) {
	m := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		EmbeddedFS:      assets.DefaultThemeFS,
	})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.GetForLocale(DefaultThemeID, "zh-CN")
	}
}

func BenchmarkManagerGetReadOnlyForLocale(b *testing.B) {
	m := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		EmbeddedFS:      assets.DefaultThemeFS,
	})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.GetReadOnlyForLocale(DefaultThemeID, "zh-CN")
	}
}

func BenchmarkManagerListForLocale(b *testing.B) {
	m := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		EmbeddedFS:      assets.DefaultThemeFS,
	})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.ListForLocale("zh-CN")
	}
}

func BenchmarkManagerListReadOnlyForLocale(b *testing.B) {
	m := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		EmbeddedFS:      assets.DefaultThemeFS,
	})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.ListReadOnlyForLocale("zh-CN")
	}
}
