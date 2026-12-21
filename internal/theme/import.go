package theme

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"maidoro/internal/i18n"
)

const maxImportTotalBytes = 256 << 20 // 256 MiB safety cap

type zipThemeRoot struct {
	prefix  string
	themeID string
}

// ImportThemeZip safely extracts one or more theme packs from zipPath into the user themes
// directory (%APPDATA%\Maidoro\themes\), reloads themes, and returns the imported theme IDs.
//
// Supported zip layouts:
//  1. theme.json at archive root (themeID derived from theme.json id or zip filename)
//  2. <id>/theme.json
//  3. themes/<id>/theme.json
func (m *Manager) ImportThemeZip(zipPath string) ([]string, error) {
	return m.ImportThemeZipLocalized(zipPath, i18n.ZhCN)
}

// ImportThemeZipLocalized extracts theme packs and returns localized error messages.
func (m *Manager) ImportThemeZipLocalized(zipPath, locale string) ([]string, error) {
	if m.userThemesDir == "" {
		return nil, errors.New(i18n.T(locale, "theme.err.noUserDir"))
	}
	if err := os.MkdirAll(m.userThemesDir, 0o755); err != nil {
		return nil, errors.New(i18n.T(locale, "theme.err.mkdirUserDir", err))
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, errors.New(i18n.T(locale, "theme.err.openZip", err))
	}
	defer zr.Close()

	// Pass 1: validate every entry against Zip Slip and discover theme roots.
	rootsByPrefix := make(map[string]zipThemeRoot)
	for _, f := range zr.File {
		norm, skip, err := normalizeZipEntry(f.Name, locale)
		if err != nil {
			return nil, err
		}
		if skip || f.FileInfo().IsDir() {
			continue
		}

		parts := strings.Split(norm, "/")
		if parts[len(parts)-1] != "theme.json" {
			continue
		}

		// Validate theme.json is valid JSON.
		raw, err := readZipEntryBytes(f, 4<<20)
		if err != nil {
			return nil, errors.New(i18n.T(locale, "theme.err.readEntry", norm, err))
		}
		var parsed rawManifest
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, errors.New(i18n.T(locale, "theme.err.invalidJSON", norm, err))
		}

		var prefix, tid string
		switch len(parts) {
		case 1:
			// Layout 1: theme.json at root
			prefix = ""
			tid = strings.TrimSpace(parsed.ID)
			if tid == "" {
				base := filepath.Base(zipPath)
				tid = strings.TrimSuffix(base, filepath.Ext(base))
			}
		case 2:
			// Layout 2: <id>/theme.json
			prefix = parts[0] + "/"
			tid = parts[0]
		case 3:
			// Layout 3: themes/<id>/theme.json
			if strings.EqualFold(parts[0], "themes") {
				prefix = parts[0] + "/" + parts[1] + "/"
				tid = parts[1]
			} else {
				continue
			}
		default:
			continue
		}

		tid = sanitizeThemeID(tid)
		if tid == "" {
			return nil, errors.New(i18n.T(locale, "theme.err.invalidID", norm))
		}
		rootsByPrefix[prefix] = zipThemeRoot{prefix: prefix, themeID: tid}
	}

	if len(rootsByPrefix) == 0 {
		return nil, errors.New(i18n.T(locale, "theme.err.noManifest"))
	}

	roots := make([]zipThemeRoot, 0, len(rootsByPrefix))
	for _, r := range rootsByPrefix {
		roots = append(roots, r)
	}
	sort.Slice(roots, func(i, j int) bool {
		return roots[i].themeID < roots[j].themeID
	})

	absUserDir, err := filepath.Abs(m.userThemesDir)
	if err != nil {
		return nil, errors.New(i18n.T(locale, "theme.err.resolveUserDir", err))
	}

	// Pass 2: extract files belonging to each discovered theme root.
	var totalWritten int64
	for _, root := range roots {
		targetRoot := filepath.Join(absUserDir, root.themeID)
		if !isSubPath(absUserDir, targetRoot) {
			return nil, errors.New(i18n.T(locale, "theme.err.unsafeTarget", root.themeID))
		}
		if err := os.MkdirAll(targetRoot, 0o755); err != nil {
			return nil, errors.New(i18n.T(locale, "theme.err.mkdirTheme", targetRoot, err))
		}

		for _, f := range zr.File {
			norm, skip, err := normalizeZipEntry(f.Name, locale)
			if err != nil {
				return nil, err
			}
			if skip || f.FileInfo().IsDir() {
				continue
			}

			var rel string
			if root.prefix == "" {
				rel = norm
			} else {
				if !strings.HasPrefix(norm, root.prefix) {
					continue
				}
				rel = strings.TrimPrefix(norm, root.prefix)
			}
			if rel == "" {
				continue
			}

			destPath := filepath.Join(targetRoot, filepath.FromSlash(rel))
			if !isSubPath(targetRoot, destPath) {
				return nil, errors.New(i18n.T(locale, "theme.err.unsafeEntry", f.Name))
			}

			if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
				return nil, errors.New(i18n.T(locale, "theme.err.mkdirDest", err))
			}

			n, err := extractZipFile(f, destPath, maxImportTotalBytes-totalWritten, locale)
			if err != nil {
				return nil, err
			}
			totalWritten += n
		}
	}

	m.Reload()

	importedIDs := make([]string, len(roots))
	for i, r := range roots {
		importedIDs[i] = r.themeID
	}
	return importedIDs, nil
}

func normalizeZipEntry(raw, locale string) (norm string, skip bool, err error) {
	s := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(s, "/") || (len(s) >= 2 && s[1] == ':') {
		return "", false, errors.New(i18n.T(locale, "theme.err.absPath", raw))
	}
	for _, seg := range strings.Split(s, "/") {
		if seg == ".." {
			return "", false, errors.New(i18n.T(locale, "theme.err.traversal", raw))
		}
	}
	s = strings.Trim(s, "/")
	if s == "" || s == "." {
		return "", true, nil
	}
	parts := strings.Split(s, "/")
	if parts[0] == "__MACOSX" {
		return "", true, nil
	}
	base := parts[len(parts)-1]
	if base == ".DS_Store" || strings.EqualFold(base, "Thumbs.db") {
		return "", true, nil
	}
	return s, false, nil
}

func sanitizeThemeID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" || id == "." || id == ".." {
		return ""
	}
	if strings.ContainsAny(id, `/\:*?"<>|`) {
		return ""
	}
	return id
}

func isSubPath(baseDir, targetPath string) bool {
	rel, err := filepath.Rel(baseDir, targetPath)
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

func readZipEntryBytes(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, limit))
}

func extractZipFile(f *zip.File, destPath string, remaining int64, locale string) (int64, error) {
	if remaining <= 0 {
		return 0, errors.New(i18n.T(locale, "theme.err.sizeLimit"))
	}
	rc, err := f.Open()
	if err != nil {
		return 0, errors.New(i18n.T(locale, "theme.err.openEntry", f.Name, err))
	}
	defer rc.Close()

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, errors.New(i18n.T(locale, "theme.err.writeFile", destPath, err))
	}
	defer out.Close()

	n, err := io.Copy(out, io.LimitReader(rc, remaining+1))
	if err != nil {
		return n, errors.New(i18n.T(locale, "theme.err.extractFile", f.Name, err))
	}
	if n > remaining {
		return n, errors.New(i18n.T(locale, "theme.err.sizeLimit"))
	}
	return n, nil
}
