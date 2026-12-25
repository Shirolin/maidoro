package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"unicode/utf16"

	"maidoro/internal/i18n"
	"maidoro/internal/timer"
)

const (
	trayIconSize        = 64
	trayProgressBuckets = 20
	trayTooltipMaxUTF16 = 127
	trayIconAA          = 1.0
	trayRingRadius      = 22.0
	trayRingHalfWidth   = 4.0
	trayDiscRadius      = 30.0
	trayDotRadius       = 5.0
	trayPauseBarOffset  = 5.5
	trayPauseBarHalfH   = 8.0
	trayPauseBarRadius  = 2.4
)

var (
	trayColorFocus    = color.NRGBA{R: 242, G: 123, B: 155, A: 255} // #F27B9B
	trayColorOvertime = color.NRGBA{R: 245, G: 158, B: 11, A: 255}  // #F59E0B
	trayColorBreak    = color.NRGBA{R: 73, G: 198, B: 198, A: 255}  // #49C6C6
	trayColorPaused   = color.NRGBA{R: 229, G: 161, B: 75, A: 255}  // #E5A14B

	trayDiscDark   = color.NRGBA{R: 22, G: 32, B: 48, A: 220}
	trayDiscLight  = color.NRGBA{R: 248, G: 250, B: 252, A: 235}
	trayTrackDark  = color.NRGBA{R: 148, G: 163, B: 184, A: 96}
	trayTrackLight = color.NRGBA{R: 100, G: 116, B: 139, A: 110}
)

func trayProgressStep(snap timer.Snapshot) int {
	if snap.Overtime {
		return trayProgressBuckets
	}
	p := min(max(snap.Progress, 0), 1)
	return int(math.Floor(p * float64(trayProgressBuckets)))
}

func trayIconKey(activeTheme string, themeVer int64, taskbarDark bool, snap timer.Snapshot) string {
	if snap.State == timer.StateIdle {
		return fmt.Sprintf("static:%s:%d:idle", activeTheme, themeVer)
	}
	return fmt.Sprintf("dyn:%s:%s:%t:%t:%d", snap.State, snap.Phase, snap.Overtime, taskbarDark, trayProgressStep(snap))
}

func renderTrayProgressIcon(snap timer.Snapshot, taskbarDark bool) ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, trayIconSize, trayIconSize))
	cx := float64(trayIconSize) / 2
	cy := float64(trayIconSize) / 2
	accent := trayAccentColor(snap)
	disc := trayDiscLight
	track := trayTrackLight
	if taskbarDark {
		disc = trayDiscDark
		track = trayTrackDark
	}

	step := trayProgressStep(snap)
	sweep := float64(step) / float64(trayProgressBuckets) * 2 * math.Pi
	const start = -math.Pi / 2
	paused := snap.State == timer.StatePaused

	for y := 0; y < trayIconSize; y++ {
		py := float64(y) + 0.5
		for x := 0; x < trayIconSize; x++ {
			px := float64(x) + 0.5
			r := math.Hypot(px-cx, py-cy)
			pix := overlayNRGBA(color.NRGBA{}, disc, coverage(r-trayDiscRadius))
			pix = overlayNRGBA(pix, track, coverage(math.Abs(r-trayRingRadius)-trayRingHalfWidth))
			if step > 0 {
				pix = overlayNRGBA(pix, accent, coverage(sdfArc(px, py, cx, cy, r, trayRingRadius, trayRingHalfWidth, start, sweep)))
			}
			if paused {
				dL := sdfCapsule(px, py, cx-trayPauseBarOffset, cy-trayPauseBarHalfH, cx-trayPauseBarOffset, cy+trayPauseBarHalfH, trayPauseBarRadius)
				dR := sdfCapsule(px, py, cx+trayPauseBarOffset, cy-trayPauseBarHalfH, cx+trayPauseBarOffset, cy+trayPauseBarHalfH, trayPauseBarRadius)
				pix = overlayNRGBA(pix, accent, coverage(math.Min(dL, dR)))
			} else {
				pix = overlayNRGBA(pix, accent, coverage(r-trayDotRadius))
			}
			img.SetNRGBA(x, y, pix)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func formatTrayTooltip(locale string, snap timer.Snapshot) string {
	if snap.State == timer.StateIdle {
		tip := i18n.T(locale, "tray.tooltip.idle")
		if snap.ActiveTag != "" {
			tip += " · #" + snap.ActiveTag
		}
		return truncateTrayTooltip(tip)
	}

	statusLabel := trayStatusLabel(locale, snap)
	displaySec := snap.RemainingSeconds
	if snap.Overtime {
		displaySec = snap.OvertimeSeconds
	} else if snap.Mode == timer.ModeStopwatch {
		displaySec = snap.ElapsedSeconds
	}
	timeLabel := formatMMSS(displaySec)
	if snap.Overtime {
		timeLabel = "+" + timeLabel
	}
	tip := fmt.Sprintf("Maidoro · %s %s", statusLabel, timeLabel)
	if snap.ActiveTag != "" && snap.Phase == timer.PhaseFocus {
		tip += " · #" + snap.ActiveTag
	}
	return truncateTrayTooltip(tip)
}

func trayStatusLabel(locale string, snap timer.Snapshot) string {
	switch snap.State {
	case timer.StateFocus:
		if snap.Overtime {
			return i18n.T(locale, "tray.status.overtime")
		}
		if snap.Mode == timer.ModeStopwatch {
			return i18n.T(locale, "tray.status.flow")
		}
		return i18n.T(locale, "tray.status.focus")
	case timer.StateShortBreak:
		return i18n.T(locale, "tray.status.shortBreak")
	case timer.StateLongBreak:
		return i18n.T(locale, "tray.status.longBreak")
	case timer.StatePaused:
		return i18n.T(locale, "tray.status.paused")
	default:
		return i18n.T(locale, "tray.status.idle")
	}
}

func truncateTrayTooltip(s string) string {
	units := utf16.Encode([]rune(s))
	if len(units) <= trayTooltipMaxUTF16 {
		return s
	}
	units = units[:trayTooltipMaxUTF16]
	if n := len(units); n > 0 && units[n-1] >= 0xD800 && units[n-1] <= 0xDBFF {
		units = units[:n-1]
	}
	return string(utf16.Decode(units))
}

func trayAccentColor(snap timer.Snapshot) color.NRGBA {
	if snap.Overtime {
		return trayColorOvertime
	}
	switch snap.State {
	case timer.StateShortBreak, timer.StateLongBreak:
		return trayColorBreak
	case timer.StatePaused:
		return trayColorPaused
	default:
		return trayColorFocus
	}
}

func sdfArc(px, py, cx, cy, r, radius, halfW, start, sweep float64) float64 {
	if sweep >= 2*math.Pi-1e-6 {
		return math.Abs(r-radius) - halfW
	}
	if sweep <= 0 {
		return math.Hypot(px-(cx+radius*math.Cos(start)), py-(cy+radius*math.Sin(start))) - halfW
	}
	ang := math.Mod(math.Atan2(py-cy, px-cx)-start, 2*math.Pi)
	if ang < 0 {
		ang += 2 * math.Pi
	}
	if ang <= sweep {
		return math.Abs(r-radius) - halfW
	}
	sx, sy := cx+radius*math.Cos(start), cy+radius*math.Sin(start)
	ex, ey := cx+radius*math.Cos(start+sweep), cy+radius*math.Sin(start+sweep)
	return math.Min(math.Hypot(px-sx, py-sy)-halfW, math.Hypot(px-ex, py-ey)-halfW)
}

func sdfCapsule(px, py, ax, ay, bx, by, radius float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	h := 0.0
	if denom := bax*bax + bay*bay; denom > 0 {
		h = min(max((pax*bax+pay*bay)/denom, 0), 1)
	}
	return math.Hypot(pax-bax*h, pay-bay*h) - radius
}

func coverage(sdf float64) float64 {
	t := min(max((trayIconAA-sdf)/(2*trayIconAA), 0), 1)
	return t * t * (3 - 2*t)
}

func overlayNRGBA(dst, src color.NRGBA, cov float64) color.NRGBA {
	if cov <= 0 {
		return dst
	}
	sa := float64(src.A) / 255 * min(cov, 1)
	if sa <= 0 {
		return dst
	}
	da := float64(dst.A) / 255
	outA := sa + da*(1-sa)
	if outA <= 0 {
		return color.NRGBA{}
	}
	inv := 1 - sa
	return color.NRGBA{
		R: uint8(math.Round((float64(src.R)*sa + float64(dst.R)*da*inv) / outA)),
		G: uint8(math.Round((float64(src.G)*sa + float64(dst.G)*da*inv) / outA)),
		B: uint8(math.Round((float64(src.B)*sa + float64(dst.B)*da*inv) / outA)),
		A: uint8(math.Round(outA * 255)),
	}
}
