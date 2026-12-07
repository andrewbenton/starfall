package game

import "math"

// clamp confines v to [lo, hi].
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// dist returns the Euclidean distance between two points.
func dist(x1, y1, x2, y2 float64) float64 {
	return math.Hypot(x2-x1, y2-y1)
}

// moveToward moves (x, y) toward (tx, ty) by at most step units, snapping
// onto the target when the step covers the remaining distance.
func moveToward(x, y, tx, ty, step float64) (float64, float64) {
	dx, dy := tx-x, ty-y
	d := math.Hypot(dx, dy)
	if d <= step || d == 0 {
		return tx, ty
	}
	return x + dx/d*step, y + dy/d*step
}

// bezier evaluates a quadratic Bezier curve with control points
// (x0,y0), (cx,cy), (x1,y1) at t in [0, 1].
func bezier(x0, y0, cx, cy, x1, y1, t float64) (float64, float64) {
	u := 1 - t
	x := u*u*x0 + 2*u*t*cx + t*t*x1
	y := u*u*y0 + 2*u*t*cy + t*t*y1
	return x, y
}
