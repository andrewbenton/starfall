//go:build js && wasm

package render

import (
	"math/rand"

	"starfall/internal/game"
)

// Nebula backdrop composition: a handful of large, very faint blobs drift
// slower than the stars (parallax depth). Each blob is three nested quads
// with rising alpha, which fakes a soft glow without extra shader work.
// sprite_test.go counts these quads in the worst-case vertex budget.
const (
	nebulaCount  = 7
	nebulaLayers = 3
)

// nebulaLayerShape scales the blob's outer quad and boosts the alpha of each
// inner layer, brightest at the center.
var nebulaLayerShape = [nebulaLayers][2]float32{
	{1.00, 1.0}, // outer halo
	{0.62, 1.7}, // mid glow
	{0.30, 2.6}, // bright core
}

// Starfield is a decorative parallax backdrop: tinted stars plus faint
// nebula blobs, both repainted with the current stage's theme. It lives in
// the render package on purpose: it is fed real (non-fixed) frame time and
// never touches the simulation, so it cannot affect determinism.
type Starfield struct {
	n      int
	x, y   []float32
	speed  []float32
	size   []float32
	bright []float32

	// Nebula blobs: center position, half-extents, drift speed, base alpha,
	// and which of the theme's two nebula tints the blob uses.
	nebX, nebY   []float32
	nebHW, nebHH []float32
	nebSpeed     []float32
	nebAlpha     []float32
	nebTint      []int
	rng          *rand.Rand
}

// NewStarfield creates n stars spread across the world, plus the nebula
// blobs that give each stage's backdrop its color identity.
func NewStarfield(n int) *Starfield {
	sf := &Starfield{
		n:      n,
		x:      make([]float32, n),
		y:      make([]float32, n),
		speed:  make([]float32, n),
		size:   make([]float32, n),
		bright: make([]float32, n),
		rng:    rand.New(rand.NewSource(20261205)),
	}
	for i := 0; i < n; i++ {
		sf.x[i] = float32(sf.rng.Float64() * game.WorldWidth)
		sf.y[i] = float32(sf.rng.Float64() * game.WorldHeight)
		sf.speed[i] = 18 + float32(sf.rng.Float64())*70
		sf.size[i] = 1 + float32(sf.rng.Float64())*1.8
		sf.bright[i] = float32(0.2 + 0.6*sf.rng.Float64())
	}
	sf.nebX = make([]float32, nebulaCount)
	sf.nebY = make([]float32, nebulaCount)
	sf.nebHW = make([]float32, nebulaCount)
	sf.nebHH = make([]float32, nebulaCount)
	sf.nebSpeed = make([]float32, nebulaCount)
	sf.nebAlpha = make([]float32, nebulaCount)
	sf.nebTint = make([]int, nebulaCount)
	for i := 0; i < nebulaCount; i++ {
		w := 150 + float32(sf.rng.Float64())*190 // 150..340 world units wide
		h := w * (0.55 + float32(sf.rng.Float64())*0.35)
		sf.nebX[i] = float32(sf.rng.Float64() * game.WorldWidth)
		sf.nebY[i] = float32(sf.rng.Float64() * game.WorldHeight)
		sf.nebHW[i] = w / 2
		sf.nebHH[i] = h / 2
		// Nebulae drift far slower than stars: they read as distant clouds.
		sf.nebSpeed[i] = 5 + float32(sf.rng.Float64())*9
		sf.nebAlpha[i] = 0.030 + float32(sf.rng.Float64())*0.025
		sf.nebTint[i] = i % 2
	}
	return sf
}

// Update advances the stars and nebulae by dt real seconds, wrapping at the
// bottom of the world.
func (sf *Starfield) Update(dt float64) {
	for i := 0; i < sf.n; i++ {
		sf.y[i] += sf.speed[i] * float32(dt)
		if sf.y[i] > game.WorldHeight+4 {
			sf.y[i] = -4
			sf.x[i] = float32(sf.rng.Float64() * game.WorldWidth)
		}
	}
	for i := 0; i < nebulaCount; i++ {
		sf.nebY[i] += sf.nebSpeed[i] * float32(dt)
		// Once the blob is fully below the world, re-enter from the top.
		if float64(sf.nebY[i])-float64(sf.nebHH[i]) > game.WorldHeight+20 {
			sf.nebY[i] = -sf.nebHH[i] - 20
			sf.nebX[i] = float32(sf.rng.Float64() * game.WorldWidth)
		}
	}
}

// draw paints the backdrop for the current stage theme: nebula blobs first
// (behind everything), then the stars tinted to match.
func (sf *Starfield) draw(r *Renderer, th stageTheme) {
	tints := [2]Color{th.NebulaA, th.NebulaB}
	for i := 0; i < nebulaCount; i++ {
		c := tints[sf.nebTint[i]]
		for _, l := range nebulaLayerShape {
			w := float64(sf.nebHW[i]) * 2 * float64(l[0])
			h := float64(sf.nebHH[i]) * 2 * float64(l[0])
			a := float64(sf.nebAlpha[i]) * float64(l[1])
			r.Quad(
				float64(sf.nebX[i])-w/2, float64(sf.nebY[i])-h/2,
				w, h,
				Color{R: c.R, G: c.G, B: c.B, A: float32(a)},
			)
		}
	}
	for i := 0; i < sf.n; i++ {
		c := Color{R: th.Star.R, G: th.Star.G, B: th.Star.B, A: sf.bright[i]}
		s := float64(sf.size[i])
		r.Quad(float64(sf.x[i]), float64(sf.y[i]), s, s, c)
	}
}
