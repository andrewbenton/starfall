package render

import (
	"testing"

	"starfall/internal/game"
)

func TestRestartButtonRectInsideWorld(t *testing.T) {
	x, y, w, h := RestartButtonRect()
	if w <= 0 || h <= 0 {
		t.Fatalf("button must have positive size, got %vx%v", w, h)
	}
	if x < 0 || y < 0 || x+w > game.WorldWidth || y+h > game.WorldHeight {
		t.Fatalf("button rect (%v,%v %vx%v) escapes world %vx%v",
			x, y, w, h, game.WorldWidth, game.WorldHeight)
	}
	// Should sit horizontally centered in the lower half of the screen, clear
	// of the standings (upper area) and the keyboard-hint footer (y=812).
	cx := x + w/2
	if cx < game.WorldWidth/2-1 || cx > game.WorldWidth/2+1 {
		t.Errorf("button should be horizontally centered, center x=%v", cx)
	}
	if y+h >= 812 {
		t.Errorf("button (bottom %v) would overlap the footer at y=812", y+h)
	}
}

func TestPointInRect(t *testing.T) {
	// rect: x=100, y=200, w=50, h=30 → spans [100,150] x [200,230]
	cases := []struct {
		px, py float64
		want   bool
	}{
		{125, 215, true},  // center
		{100, 200, true},  // top-left corner (inclusive)
		{150, 230, true},  // bottom-right corner (inclusive)
		{99, 215, false},  // just left
		{151, 215, false}, // just right
		{125, 199, false}, // just above
		{125, 231, false}, // just below
	}
	for _, c := range cases {
		if got := PointInRect(c.px, c.py, 100, 200, 50, 30); got != c.want {
			t.Errorf("PointInRect(%v,%v) = %v, want %v", c.px, c.py, got, c.want)
		}
	}
}

func TestWorldFromClient(t *testing.T) {
	// Canvas displayed at (50,100) with CSS size 400x450 (half of 800x900).
	const left, top, w, h = 50.0, 100.0, 400.0, 450.0

	if wx, wy := WorldFromClient(left, top, left, top, w, h); wx != 0 || wy != 0 {
		t.Errorf("canvas top-left → (%v,%v), want (0,0)", wx, wy)
	}
	if wx, wy := WorldFromClient(left+w/2, top+h/2, left, top, w, h); wx != game.WorldWidth/2 || wy != game.WorldHeight/2 {
		t.Errorf("canvas center → (%v,%v), want (%v,%v)", wx, wy, game.WorldWidth/2, game.WorldHeight/2)
	}
	if wx, _ := WorldFromClient(left+w*0.25, top, left, top, w, h); wx != game.WorldWidth*0.25 {
		t.Errorf("quarter across → %v, want %v", wx, game.WorldWidth*0.25)
	}
	// A degenerate rect must not produce NaN/Inf.
	if wx, wy := WorldFromClient(10, 10, 0, 0, 0, 0); wx != 0 || wy != 0 {
		t.Errorf("degenerate rect → (%v,%v), want (0,0)", wx, wy)
	}
}

func TestRestartButtonHitTest(t *testing.T) {
	// Guards the contract between drawing and input: the button's own center
	// must hit-test true, and points clearly outside must not.
	x, y, w, h := RestartButtonRect()
	if !PointInRect(x+w/2, y+h/2, x, y, w, h) {
		t.Error("button center should be inside the button rect")
	}
	if PointInRect(x+w/2, y-10, x, y, w, h) {
		t.Error("point above the button should not hit")
	}
	if PointInRect(0, 0, x, y, w, h) {
		t.Error("world origin should not hit the button")
	}
}
