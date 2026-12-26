package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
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

type trayIconCacheKey struct {
	accent      color.NRGBA
	taskbarDark bool
	paused      bool
	step        int
}

type trayPNGBufferPool struct {
	pool sync.Pool
}

func (p *trayPNGBufferPool) Get() *png.EncoderBuffer {
	if v := p.pool.Get(); v != nil {
		return v.(*png.EncoderBuffer)
	}
	return nil
}

func (p *trayPNGBufferPool) Put(b *png.EncoderBuffer) {
	p.pool.Put(b)
}

var (
	trayIconCacheMu sync.RWMutex
	trayIconCache   = make(map[trayIconCacheKey][]byte, 32)
	trayPNGEncoder  = png.Encoder{
		CompressionLevel: png.BestSpeed,
		BufferPool:       &trayPNGBufferPool{},
	}
	trayImgPool = sync.Pool{
		New: func() any {
			return image.NewNRGBA(image.Rect(0, 0, trayIconSize, trayIconSize))
		},
	}
)

func renderTrayProgressIcon(snap timer.Snapshot, taskbarDark bool) ([]byte, error) {
	key := trayIconCacheKey{
		accent:      trayAccentColor(snap),
		taskbarDark: taskbarDark,
		paused:      snap.State == timer.StatePaused,
		step:        trayProgressStep(snap),
	}

	trayIconCacheMu.RLock()
	if cached, ok := trayIconCache[key]; ok {
		trayIconCacheMu.RUnlock()
		return cached, nil
	}
	trayIconCacheMu.RUnlock()

	data, err := renderTrayProgressIconUncached(key)
	if err != nil {
		return nil, err
	}

	trayIconCacheMu.Lock()
	if existing, ok := trayIconCache[key]; ok {
		trayIconCacheMu.Unlock()
		return existing, nil
	}
	trayIconCache[key] = data
	trayIconCacheMu.Unlock()
	return data, nil
}

func renderTrayProgressIconUncached(key trayIconCacheKey) ([]byte, error) {
	img := trayImgPool.Get().(*image.NRGBA)
	defer trayImgPool.Put(img)

	const (
		cx    = float64(trayIconSize) / 2
		cy    = float64(trayIconSize) / 2
		start = -math.Pi / 2
	)
	accent := key.accent
	disc := trayDiscLight
	track := trayTrackLight
	if key.taskbarDark {
		disc = trayDiscDark
		track = trayTrackDark
	}

	step := key.step
	sweep := float64(step) / float64(trayProgressBuckets) * 2 * math.Pi
	fullArc := sweep >= 2*math.Pi-1e-6
	sx, sy := cx+trayRingRadius*math.Cos(start), cy+trayRingRadius*math.Sin(start)
	ex, ey := cx+trayRingRadius*math.Cos(start+sweep), cy+trayRingRadius*math.Sin(start+sweep)
	paused := key.paused

	pixBuf := img.Pix
	stride := img.Stride
	for y := 0; y < trayIconSize; y++ {
		py := float64(y) + 0.5
		dy := py - cy
		rowOff := y * stride
		for x := 0; x < trayIconSize; x++ {
			px := float64(x) + 0.5
			dx := px - cx
			r := math.Sqrt(dx*dx + dy*dy)
			pix := overlayNRGBA(color.NRGBA{}, disc, coverage(r-trayDiscRadius))
			pix = overlayNRGBA(pix, track, coverage(math.Abs(r-trayRingRadius)-trayRingHalfWidth))
			if step > 0 {
				var dArc float64
				if fullArc {
					dArc = math.Abs(r-trayRingRadius) - trayRingHalfWidth
				} else {
					ang := math.Atan2(dy, dx) - start
					if ang < 0 {
						ang += 2 * math.Pi
					} else if ang >= 2*math.Pi {
						ang -= 2 * math.Pi
					}
					if ang <= sweep {
						dArc = math.Abs(r-trayRingRadius) - trayRingHalfWidth
					} else {
						dArc = math.Min(
							math.Sqrt((px-sx)*(px-sx)+(py-sy)*(py-sy))-trayRingHalfWidth,
							math.Sqrt((px-ex)*(px-ex)+(py-ey)*(py-ey))-trayRingHalfWidth,
						)
					}
				}
				pix = overlayNRGBA(pix, accent, coverage(dArc))
			}
			if paused {
				dL := sdfCapsule(px, py, cx-trayPauseBarOffset, cy-trayPauseBarHalfH, cx-trayPauseBarOffset, cy+trayPauseBarHalfH, trayPauseBarRadius)
				dR := sdfCapsule(px, py, cx+trayPauseBarOffset, cy-trayPauseBarHalfH, cx+trayPauseBarOffset, cy+trayPauseBarHalfH, trayPauseBarRadius)
				pix = overlayNRGBA(pix, accent, coverage(math.Min(dL, dR)))
			} else {
				pix = overlayNRGBA(pix, accent, coverage(r-trayDotRadius))
			}
			off := rowOff + x*4
			pixBuf[off] = pix.R
			pixBuf[off+1] = pix.G
			pixBuf[off+2] = pix.B
			pixBuf[off+3] = pix.A
		}
	}

	var buf bytes.Buffer
	buf.Grow(2048)
	if err := trayPNGEncoder.Encode(&buf, img); err != nil {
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
