package theme

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"maidoro/internal/assets"
)

type discardResponseWriter struct {
	header http.Header
	code   int
	bytes  int64
}

func (d *discardResponseWriter) Header() http.Header {
	if d.header == nil {
		d.header = make(http.Header, 8)
	}
	return d.header
}

func (d *discardResponseWriter) WriteHeader(code int) {
	d.code = code
}

func (d *discardResponseWriter) Write(p []byte) (int, error) {
	d.bytes += int64(len(p))
	return len(p), nil
}

var _ io.Writer = (*discardResponseWriter)(nil)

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

func BenchmarkServeAsset_Range32K(b *testing.B) {
	m := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		EmbeddedFS:      assets.DefaultThemeFS,
	})
	h := m.Handler()
	req := httptest.NewRequest(http.MethodGet, "/pink-maid/assets/celebrate-enter.webm?v=1", nil)
	req.Header.Set("Range", "bytes=0-32767")

	// Sanity check once
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Body.Len() != 32768 {
		b.Fatalf("unexpected response: code=%d len=%d", rec.Code, rec.Body.Len())
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := &discardResponseWriter{}
		h.ServeHTTP(w, req)
		if w.code != http.StatusPartialContent || w.bytes != 32768 {
			b.Fatalf("unexpected code=%d bytes=%d", w.code, w.bytes)
		}
	}
}

func BenchmarkServeAsset_FullWebM(b *testing.B) {
	m := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		EmbeddedFS:      assets.DefaultThemeFS,
	})
	h := m.Handler()
	req := httptest.NewRequest(http.MethodGet, "/pink-maid/assets/celebrate-enter.webm?v=1", nil)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := &discardResponseWriter{}
		h.ServeHTTP(w, req)
		if w.bytes < 1000000 {
			b.Fatalf("unexpected bytes=%d", w.bytes)
		}
	}
}

func BenchmarkServeAsset_Conditional304(b *testing.B) {
	m := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		EmbeddedFS:      assets.DefaultThemeFS,
	})
	h := m.Handler()
	initReq := httptest.NewRequest(http.MethodGet, "/pink-maid/assets/celebrate-enter.webm", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, initReq)
	etag := rec.Header().Get("ETag")
	if etag == "" {
		b.Fatalf("expected non-empty ETag header")
	}

	req := httptest.NewRequest(http.MethodGet, "/pink-maid/assets/celebrate-enter.webm", nil)
	req.Header.Set("If-None-Match", etag)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := &discardResponseWriter{}
		h.ServeHTTP(w, req)
		if w.code != http.StatusNotModified {
			b.Fatalf("expected 304, got %d", w.code)
		}
	}
}

func BenchmarkManagerReload(b *testing.B) {
	m := NewManager(Options{
		BuiltinThemesFS: assets.BuiltinThemesFS,
		EmbeddedFS:      assets.DefaultThemeFS,
	})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.Reload()
	}
}
