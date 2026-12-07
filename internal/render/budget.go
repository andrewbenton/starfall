// Vertex-batch budget. This file intentionally carries no js/wasm build tag:
// the limits are pure integers, so sprite tests can prove a full screen of
// pixel-art sprites still fits the batch natively.

package render

const (
	floatsPerVertex = 6 // x, y, r, g, b, a
	maxVertices     = 65536
	maxFloats       = maxVertices * floatsPerVertex
)

// spriteFits reports whether n vertices can be staged in one batch. It is
// pure so tests can exercise the budget arithmetic.
func spriteFits(n int) bool { return n <= maxVertices }
