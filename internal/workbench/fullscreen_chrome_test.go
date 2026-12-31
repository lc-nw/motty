package workbench

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestFullscreenTerminalHidesWindowChrome(t *testing.T) {
	state, _, _, _ := liveSession(t)
	state.tabOrientation = tabsVertical
	size := gfx.Size{Width: 1400, Height: 900}
	state.Resize(size)

	var canvas gfx.Canvas
	state.Paint(&canvas, size)
	if state.navigationRailWidth() == 0 || state.verticalTabsColumn(size) == 0 {
		t.Fatal("vertical tabs sidebar is not shown before fullscreen")
	}
	if bounds := state.workspacePixelBounds(size); bounds.Y != windowBarHeight || bounds.X == 0 {
		t.Fatalf("workspace bounds before fullscreen = %+v, want below the bar and beside the sidebar", bounds)
	}
	tabHit := hitTabList.At(int(state.deck.ActiveWorkspace()))
	if _, ok := hitByID(&canvas, tabHit); !ok {
		t.Fatal("sidebar tab is missing before fullscreen")
	}

	state.SetWindowFullscreen(true)
	if !state.fullscreenChromeHidden() {
		t.Fatal("fullscreen terminal did not hide the window chrome")
	}
	for name, got := range map[string]float32{
		"navigationRail":     state.navigationRailWidth(),
		"verticalTabsColumn": state.verticalTabsColumn(size),
		"sideReserve":        state.toolbarDockSideReserveFor(true, true),
		"bottomReserve":      state.toolbarDockBottomReserve(true),
	} {
		if got != 0 {
			t.Errorf("%s = %v, want 0 in fullscreen", name, got)
		}
	}
	wantBounds := gfx.Rect{Width: size.Width, Height: size.Height}
	if got := state.workspacePixelBounds(size); got != wantBounds {
		t.Fatalf("workspace bounds in fullscreen = %+v, want %+v", got, wantBounds)
	}

	canvas = gfx.Canvas{}
	state.Paint(&canvas, size)
	if _, ok := hitByID(&canvas, tabHit); ok {
		t.Fatal("sidebar tab is still present in fullscreen")
	}
	session := &state.sessions[0]
	hit, ok := hitByID(&canvas, terminalControlHit(session.ID))
	if !ok {
		t.Fatal("terminal hit is missing in fullscreen")
	}
	if hit.Bounds.Width < size.Width || hit.Bounds.Height < size.Height {
		t.Fatalf("terminal hit in fullscreen = %+v, want the whole window", hit.Bounds)
	}

	state.SetWindowFullscreen(false)
	if state.fullscreenChromeHidden() {
		t.Fatal("window chrome stayed hidden after leaving fullscreen")
	}
	if state.navigationRailWidth() == 0 || state.verticalTabsColumn(size) == 0 {
		t.Fatal("vertical tabs sidebar did not return after fullscreen")
	}
	canvas = gfx.Canvas{}
	state.Paint(&canvas, size)
	if _, ok := hitByID(&canvas, tabHit); !ok {
		t.Fatal("sidebar tab did not return after fullscreen")
	}
}
