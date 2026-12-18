package app

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestClampPositionToDisplaysDisconnectedFallback(t *testing.T) {
	displays := []mygo.Display{
		{
			Primary:  true,
			WorkArea: mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040},
		},
		{
			Primary:  false,
			WorkArea: mygo.Rectangle{X: 1920, Y: 0, Width: 1920, Height: 1040},
		},
	}

	// Valid position on secondary display stays on secondary display.
	x, y := ClampPositionToDisplays(2200, 300, 340, 430, displays)
	if x != 2200 || y != 300 {
		t.Fatalf("expected (2200,300), got (%d,%d)", x, y)
	}

	// Completely disconnected monitor coordinate resets to primary bottom-right dock.
	x, y = ClampPositionToDisplays(-3000, -3000, 340, 430, displays)
	wantX, wantY := DefaultDockPosition(displays[0].WorkArea, 340, 430)
	if x != wantX || y != wantY {
		t.Fatalf("expected primary dock (%d,%d), got (%d,%d)", wantX, wantY, x, y)
	}
}

func TestMultiMonitorDragAcrossBoundaries(t *testing.T) {
	const winW, winH = 340, 430

	t.Run("right secondary display", func(t *testing.T) {
		displays := []mygo.Display{
			{Primary: true, WorkArea: mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}},
			{Primary: false, WorkArea: mygo.Rectangle{X: 1920, Y: 0, Width: 1920, Height: 1040}},
		}
		// Drag step-by-step across x=1920 seam from primary to right secondary.
		x, y := 1500, 300
		for step := 0; step < 40; step++ {
			x, y = ClampDragPositionToDisplays(x+20, y, winW, winH, displays)
		}
		if x != 2300 || y != 300 {
			t.Fatalf("expected smooth drag across right seam to (2300,300), got (%d,%d)", x, y)
		}
		// Dragging far past right outer edge clamps to keep >= 80px visible.
		ox, oy := ClampDragPositionToDisplays(4000, 300, winW, winH, displays)
		if ox != 3840-80 || oy != 300 {
			t.Fatalf("expected outer right clamp (3760,300), got (%d,%d)", ox, oy)
		}
	})

	t.Run("left secondary display with negative coordinates", func(t *testing.T) {
		displays := []mygo.Display{
			{Primary: false, WorkArea: mygo.Rectangle{X: -1920, Y: 0, Width: 1920, Height: 1040}},
			{Primary: true, WorkArea: mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}},
		}
		// Drag step-by-step from primary (x=100) across x=0 seam into negative X on left display.
		x, y := 100, 250
		for step := 0; step < 60; step++ {
			x, y = ClampDragPositionToDisplays(x-20, y, winW, winH, displays)
		}
		if x != -1100 || y != 250 {
			t.Fatalf("expected smooth drag across left seam to (-1100,250), got (%d,%d)", x, y)
		}
		// Dragging far off left outer edge clamps to keep >= 80px visible inside left display.
		ox, _ := ClampDragPositionToDisplays(-2500, 250, winW, winH, displays)
		wantMinX := -1920 + 80 - winW
		if ox != wantMinX {
			t.Fatalf("expected outer left clamp %d, got %d", wantMinX, ox)
		}
	})

	t.Run("stacked top and bottom displays with negative Y", func(t *testing.T) {
		displays := []mygo.Display{
			{Primary: false, WorkArea: mygo.Rectangle{X: 0, Y: -1080, Width: 1920, Height: 1080}},
			{Primary: true, WorkArea: mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}},
		}
		x, y := 600, 100
		for step := 0; step < 30; step++ {
			x, y = ClampDragPositionToDisplays(x, y-20, winW, winH, displays)
		}
		if x != 600 || y != -500 {
			t.Fatalf("expected smooth drag across top seam to (600,-500), got (%d,%d)", x, y)
		}
	})

	t.Run("mixed DPI and different sizes", func(t *testing.T) {
		// Primary 1080p @ 100% (1920x1040 DIPs) + Secondary 4K @ 200% (1920x1080) or laptop 1280x680 DIPs
		displays := []mygo.Display{
			{Primary: true, ScaleFactor: 1.0, WorkArea: mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}},
			{Primary: false, ScaleFactor: 1.5, WorkArea: mygo.Rectangle{X: 1920, Y: 0, Width: 1280, Height: 680}},
		}
		// Cross from primary into smaller right display at y=200.
		x, y := 1650, 200
		for step := 0; step < 20; step++ {
			x, y = ClampDragPositionToDisplays(x+25, y, winW, winH, displays)
		}
		if x != 2150 || y != 200 {
			t.Fatalf("expected smooth cross to mixed-DPI display (2150,200), got (%d,%d)", x, y)
		}
		// Dragging below bottom of shorter secondary display clamps vertically to keep >= 80px visible.
		cx, cy := ClampDragPositionToDisplays(2200, 900, winW, winH, displays)
		if cx != 2200 || cy != 680-80 {
			t.Fatalf("expected vertical clamp (2200,600), got (%d,%d)", cx, cy)
		}
	})
}
