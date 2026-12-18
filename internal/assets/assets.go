package assets

import (
	"embed"
	"io/fs"
)

//go:embed all:builtin_themes
var rawBuiltinThemesFS embed.FS

// BuiltinThemesFS is the embedded root filesystem containing all built-in themes
// (pink-maid/ and pink-casual/ at its root).
var BuiltinThemesFS fs.FS

// DefaultThemeFS is the embedded root filesystem of the default "pink-maid" theme
// (containing theme.json, dialogues.json, assets/*, and icons/* at its root).
var DefaultThemeFS fs.FS

//go:embed icons/tray-idle.png
var TrayIdle []byte

//go:embed icons/tray-focus.png
var TrayFocus []byte

//go:embed icons/tray-break.png
var TrayBreak []byte

//go:embed icons/tray-paused.png
var TrayPaused []byte

//go:embed icons/app-icon.png
var AppIcon []byte

func init() {
	builtin, err := fs.Sub(rawBuiltinThemesFS, "builtin_themes")
	if err != nil {
		panic("assets: failed to open embedded builtin_themes: " + err.Error())
	}
	BuiltinThemesFS = builtin

	def, err := fs.Sub(rawBuiltinThemesFS, "builtin_themes/pink-maid")
	if err != nil {
		panic("assets: failed to open embedded builtin_themes/pink-maid: " + err.Error())
	}
	DefaultThemeFS = def
}
