package app

import "github.com/egoist/mygo"

// DefaultPetWindowSize returns the pet window dimensions (DIPs) for the given scale and miniMode.
func DefaultPetWindowSize(scale float64, miniMode bool) (int, int) {
	if scale < 0.6 {
		scale = 0.6
	}
	if scale > 1.8 {
		scale = 1.8
	}
	if miniMode {
		w := int(260 * scale)
		h := int(220 * scale)
		if w < 220 {
			w = 220
		}
		if h < 190 {
			h = 190
		}
		return w, h
	}
	w := int(340 * scale)
	h := int(430 * scale)
	if w < 260 {
		w = 260
	}
	if h < 320 {
		h = 320
	}
	return w, h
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
	m := 80
	if half := dim / 2; half < m {
		m = half
	}
	if m < 1 {
		m = 1
	}
	return m
}

func clampKeepVisible(x, y, winW, winH int, area mygo.Rectangle, minVisX, minVisY int) (int, int) {
	visX := min(minVisX, area.Width)
	visY := min(minVisY, area.Height)

	minX := area.X + visX - winW
	maxX := area.X + area.Width - visX
	if maxX < minX {
		x = area.X
	} else {
		if x < minX {
			x = minX
		}
		if x > maxX {
			x = maxX
		}
	}

	minY := area.Y + visY - winH
	maxY := area.Y + area.Height - visY
	if maxY < minY {
		y = area.Y
	} else {
		if y < minY {
			y = minY
		}
		if y > maxY {
			y = maxY
		}
	}
	return x, y
}

func clampFullyInside(x, y, winW, winH int, area mygo.Rectangle) (int, int) {
	minX := area.X
	maxX := area.X + area.Width - winW
	if maxX < minX {
		x = minX
	} else {
		if x < minX {
			x = minX
		}
		if x > maxX {
			x = maxX
		}
	}

	minY := area.Y
	maxY := area.Y + area.Height - winH
	if maxY < minY {
		y = minY
	} else {
		if y < minY {
			y = minY
		}
		if y > maxY {
			y = maxY
		}
	}
	return x, y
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
