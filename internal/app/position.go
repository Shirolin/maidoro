package app

import "github.com/egoist/mygo"

// DefaultPetWindowSize returns the pet window dimensions (DIPs) for the given scale and miniMode.
func DefaultPetWindowSize(scale float64, miniMode bool) (int, int) {
	scale = min(max(scale, 0.6), 1.8)
	if miniMode {
		return max(220, int(260*scale)), max(190, int(220*scale))
	}
	return max(260, int(340*scale)), max(320, int(430*scale))
}

// DefaultDockPosition returns the bottom-right work-area docking position on the primary display.
func DefaultDockPosition(primary mygo.Rectangle, winW, winH int) (int, int) {
	if primary.Width <= 0 || primary.Height <= 0 {
		return 100, 100
	}
	x := primary.X + primary.Width - winW - 24
	y := primary.Y + primary.Height - winH - 16
	return clampFullyInside(x, y, winW, winH, primary)
}

// ClampDragPositionToDisplays keeps a dragged window reachable across the union of all connected
// displays' work areas. The window can freely cross any inter-monitor boundary (including negative
// coordinates for displays left of or above primary, and mixed DPI/size monitors) while always
// keeping at least a minimum visible portion inside the nearest display's work area.
func ClampDragPositionToDisplays(x, y, winW, winH int, displays []mygo.Display) (int, int) {
	if len(displays) == 0 {
		return x, y
	}

	minVisX := minVisibleMargin(winW)
	minVisY := minVisibleMargin(winH)

	bestX, bestY := x, y
	bestDistSq := int64(-1)

	for _, d := range displays {
		wa := d.WorkArea
		if wa.Width <= 0 || wa.Height <= 0 {
			continue
		}
		cx, cy := clampKeepVisible(x, y, winW, winH, wa, minVisX, minVisY)
		dx := int64(cx - x)
		dy := int64(cy - y)
		distSq := dx*dx + dy*dy
		if distSq == 0 {
			// Already has sufficient visible overlap with this display's work area.
			return x, y
		}
		if bestDistSq < 0 || distSq < bestDistSq {
			bestDistSq = distSq
			bestX, bestY = cx, cy
		}
	}

	return bestX, bestY
}

// ClampPositionToDisplays ensures a restored or resized window of size (winW, winH) at (x, y)
// remains visible on connected displays. If the saved position lies completely outside all
// displays (e.g. a disconnected monitor), it falls back to the primary display bottom-right.
func ClampPositionToDisplays(x, y, winW, winH int, displays []mygo.Display) (int, int) {
	if len(displays) == 0 {
		return x, y
	}
	primary := displays[0].WorkArea
	for _, d := range displays {
		if d.Primary {
			primary = d.WorkArea
			break
		}
	}

	winRect := mygo.Rectangle{X: x, Y: y, Width: winW, Height: winH}
	hasOverlap := false
	for _, d := range displays {
		wa := d.WorkArea
		if wa.Width <= 0 || wa.Height <= 0 {
			continue
		}
		if intersectionArea(winRect, wa) > 0 {
			hasOverlap = true
			break
		}
	}

	if !hasOverlap {
		return DefaultDockPosition(primary, winW, winH)
	}
	return ClampDragPositionToDisplays(x, y, winW, winH, displays)
}

func minVisibleMargin(dim int) int {
	if dim <= 0 {
		return 0
	}
	return max(1, min(80, dim/2))
}

func clampAxis(val, lo, hi, fallback int) int {
	if hi < lo {
		return fallback
	}
	return min(max(val, lo), hi)
}

func clampKeepVisible(x, y, winW, winH int, area mygo.Rectangle, minVisX, minVisY int) (int, int) {
	visX := min(minVisX, area.Width)
	visY := min(minVisY, area.Height)
	return clampAxis(x, area.X+visX-winW, area.X+area.Width-visX, area.X),
		clampAxis(y, area.Y+visY-winH, area.Y+area.Height-visY, area.Y)
}

func clampFullyInside(x, y, winW, winH int, area mygo.Rectangle) (int, int) {
	return clampAxis(x, area.X, area.X+area.Width-winW, area.X),
		clampAxis(y, area.Y, area.Y+area.Height-winH, area.Y)
}

func intersectionArea(a, b mygo.Rectangle) int {
	left := max(a.X, b.X)
	top := max(a.Y, b.Y)
	right := min(a.X+a.Width, b.X+b.Width)
	bottom := min(a.Y+a.Height, b.Y+b.Height)
	if right <= left || bottom <= top {
		return 0
	}
	return (right - left) * (bottom - top)
}
