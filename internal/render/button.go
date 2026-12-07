// This file is deliberately free of build tags so the button geometry and
// hit-testing math can be unit-tested natively (like palette.go), even though
// the rest of the render package is js/wasm-only.

package render

import (
	"starfall/internal/game"
)

// RestartButtonRect returns the world-space rectangle (x, y, w, h) of the
// on-screen RESTART button drawn on the game-over screen. The renderer draws
// it and the input layer hit-tests against it; keeping a single source of
// truth here guarantees the two can never drift apart.
func RestartButtonRect() (x, y, w, h float64) {
	return 250, 628, 300, 64
}

// PointInRect reports whether (px, py) lies inside the axis-aligned rectangle
// with top-left corner (x, y) and size (w, h). Edges are inclusive.
func PointInRect(px, py, x, y, w, h float64) bool {
	return px >= x && px <= x+w && py >= y && py <= y+h
}

// WorldFromClient converts a browser client-space point (e.g. from a mouse
// event) into world coordinates, given the canvas's on-screen rectangle. The
// canvas fills an 800:900 box, so this is a normalize-and-scale that matches
// the coordinate system the HUD draws in.
func WorldFromClient(clientX, clientY, rectLeft, rectTop, rectWidth, rectHeight float64) (wx, wy float64) {
	if rectWidth <= 0 || rectHeight <= 0 {
		return 0, 0
	}
	wx = (clientX - rectLeft) / rectWidth * game.WorldWidth
	wy = (clientY - rectTop) / rectHeight * game.WorldHeight
	return wx, wy
}
