//go:build js && wasm

// Package render draws the game with WebGL on an HTML canvas. It is the
// only platform layer of the game: it reads exported simulation state and
// knows nothing about input or timing.
package render

import (
	"fmt"
	"math"
	"strings"
	"syscall/js"
	"unsafe"

	"starfall/internal/game"
)

const vertexShaderSrc = `
attribute vec2 aPos;
attribute vec4 aColor;
uniform vec4 uTransform; // scaleX, scaleY, translateX, translateY
varying vec4 vColor;
void main() {
	vColor = aColor;
	vec2 p = aPos * uTransform.xy + uTransform.zw;
	gl_Position = vec4(p, 0.0, 1.0);
}`

const fragmentShaderSrc = `
precision mediump float;
varying vec4 vColor;
void main() {
	gl_FragColor = vColor;
}`

// Renderer batches triangles into a single dynamic WebGL buffer and draws
// them with one shader program.
type Renderer struct {
	canvas js.Value
	gl     js.Value
	buf    js.Value

	locPos    js.Value
	locColor  js.Value
	locTrans  js.Value
	arrays    js.Value // gl.ARRAY_BUFFER constant
	triangles js.Value // gl.TRIANGLES constant
	blendOn   bool

	verts   []float32 // Go-side staging
	jsBytes js.Value  // JS Uint8Array we can CopyBytesToJS into
	jsVerts js.Value  // Float32Array view over jsBytes' buffer (for WebGL)
	nFloats int       // floats staged since Begin
}

// New creates a Renderer bound to the given canvas element.
func New(canvas js.Value) (*Renderer, error) {
	glAttrs := map[string]interface{}{
		"alpha":     false,
		"antialias": true,
	}
	// Integration tests load the page with ?preserve=1 so they can sample the
	// framebuffer with readPixels after the frame has been presented. It is
	// off by default because it disables some driver optimizations.
	loc := js.Global().Get("location")
	if !loc.IsUndefined() && !loc.IsNull() {
		search := loc.Get("search")
		if !search.IsUndefined() && !search.IsNull() &&
			strings.Contains(search.String(), "preserve") {
			glAttrs["preserveDrawingBuffer"] = true
		}
	}
	attrs := js.ValueOf(glAttrs)
	gl := canvas.Call("getContext", "webgl", attrs)
	if gl.IsUndefined() || gl.IsNull() {
		return nil, fmt.Errorf("webgl context unavailable")
	}

	prog := gl.Call("createProgram")
	for _, src := range []string{vertexShaderSrc, fragmentShaderSrc} {
		kind := gl.Get("VERTEX_SHADER")
		if src == fragmentShaderSrc {
			kind = gl.Get("FRAGMENT_SHADER")
		}
		sh, err := compileShader(gl, kind, src)
		if err != nil {
			return nil, err
		}
		gl.Call("attachShader", prog, sh)
	}
	gl.Call("linkProgram", prog)
	if ok := gl.Call("getProgramParameter", prog, gl.Get("LINK_STATUS")).Bool(); !ok {
		return nil, fmt.Errorf("program link: %s", gl.Call("getProgramInfoLog", prog).String())
	}
	gl.Call("useProgram", prog)

	r := &Renderer{
		canvas:    canvas,
		gl:        gl,
		locPos:    gl.Call("getAttribLocation", prog, "aPos"),
		locColor:  gl.Call("getAttribLocation", prog, "aColor"),
		locTrans:  gl.Call("getUniformLocation", prog, "uTransform"),
		arrays:    gl.Get("ARRAY_BUFFER"),
		triangles: gl.Get("TRIANGLES"),
	}
	r.verts = make([]float32, maxFloats)
	// CopyBytesToJS only accepts Uint8Array/Uint8ClampedArray, so stage into
	// a Uint8Array and hand WebGL a Float32Array view over the same buffer.
	r.jsBytes = js.Global().Get("Uint8Array").New(maxFloats * 4)
	r.jsVerts = js.Global().Get("Float32Array").New(r.jsBytes.Get("buffer"))

	r.buf = gl.Call("createBuffer")
	gl.Call("bindBuffer", r.arrays, r.buf)
	gl.Call("bufferData", r.arrays, maxFloats*4, gl.Get("DYNAMIC_DRAW"))

	// Vertex layout: position at offset 0, color after it; stride 24 bytes.
	gl.Call("enableVertexAttribArray", r.locPos)
	gl.Call("vertexAttribPointer", r.locPos, 2, gl.Get("FLOAT"), false, 24, 0)
	gl.Call("enableVertexAttribArray", r.locColor)
	gl.Call("vertexAttribPointer", r.locColor, 4, gl.Get("FLOAT"), false, 24, 8)

	// World (0,0)..(800,900) maps to clip (-1,1)..(1,-1): y is flipped.
	gl.Call("uniform4f", r.locTrans,
		2.0/game.WorldWidth, -2.0/game.WorldHeight, -1.0, 1.0)

	gl.Call("enable", gl.Get("BLEND"))
	gl.Call("blendFunc", gl.Get("SRC_ALPHA"), gl.Get("ONE_MINUS_SRC_ALPHA"))
	// The clear color is set per frame from the current stage's theme
	// (see DrawGame); the default here only covers the very first frame.
	gl.Call("clearColor", 0.012, 0.016, 0.05, 1.0)

	return r, nil
}

func compileShader(gl js.Value, kind js.Value, src string) (js.Value, error) {
	sh := gl.Call("createShader", kind)
	gl.Call("shaderSource", sh, src)
	gl.Call("compileShader", sh)
	if ok := gl.Call("getShaderParameter", sh, gl.Get("COMPILE_STATUS")).Bool(); !ok {
		return js.Value{}, fmt.Errorf("shader compile: %s", gl.Call("getShaderInfoLog", sh).String())
	}
	return sh, nil
}

// Fit resizes the drawing buffer to the canvas CSS box times the device
// pixel ratio. It is safe (and cheap) to call every frame.
func (r *Renderer) Fit() {
	dpr := js.Global().Get("devicePixelRatio").Float()
	if dpr <= 0 {
		dpr = 1
	}
	cw := r.canvas.Get("clientWidth").Float()
	ch := r.canvas.Get("clientHeight").Float()
	if cw <= 0 || ch <= 0 {
		return
	}
	w, h := int(cw*dpr), int(ch*dpr)
	if r.canvas.Get("width").Int() != w {
		r.canvas.Set("width", w)
	}
	if r.canvas.Get("height").Int() != h {
		r.canvas.Set("height", h)
	}
	r.gl.Call("viewport", 0, 0, w, h)
}

// Begin starts a new batch.
func (r *Renderer) Begin() { r.nFloats = 0 }

// Triangle queues one triangle in world coordinates.
func (r *Renderer) Triangle(x1, y1, x2, y2, x3, y3 float64, c Color) {
	r.vert(x1, y1, c)
	r.vert(x2, y2, c)
	r.vert(x3, y3, c)
}

// Quad queues an axis-aligned rectangle in world coordinates.
func (r *Renderer) Quad(x, y, w, h float64, c Color) {
	x2, y2 := x+w, y+h
	r.Triangle(x, y, x2, y, x2, y2, c)
	r.Triangle(x, y, x2, y2, x, y2, c)
}

func (r *Renderer) vert(x, y float64, c Color) {
	if r.nFloats+floatsPerVertex > len(r.verts) {
		return // batch full: drop rather than overrun
	}
	v := r.verts[r.nFloats:]
	v[0] = float32(x)
	v[1] = float32(y)
	v[2] = c.R
	v[3] = c.G
	v[4] = c.B
	v[5] = c.A
	r.nFloats += floatsPerVertex
}

// Flush uploads the staged vertices and draws the batch.
func (r *Renderer) Flush() {
	if r.nFloats == 0 {
		return
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(r.verts))), r.nFloats*4)
	js.CopyBytesToJS(r.jsBytes, b)
	// Upload only the staged floats (srcOffset 0, length nFloats elements).
	r.gl.Call("bufferSubData", r.arrays, 0, r.jsVerts, 0, r.nFloats)
	r.gl.Call("drawArrays", r.triangles, 0, r.nFloats/floatsPerVertex)
	r.nFloats = 0
}

// DrawGame renders the full scene for the current simulation state. The
// backdrop identity (background, stars, nebulae) follows the current stage,
// derived read-only from the wave number — it never feeds back into the
// simulation.
func (r *Renderer) DrawGame(g *game.Game, stars *Starfield) {
	th := themeFor(game.Stage(g.Wave))
	r.gl.Call("clearColor", float64(th.BG.R), float64(th.BG.G),
		float64(th.BG.B), float64(th.BG.A))
	r.gl.Call("clear", r.gl.Get("COLOR_BUFFER_BIT"))
	r.Begin()
	if stars != nil {
		stars.draw(r, th)
	}
	for _, e := range g.Enemies {
		if e.Active && !e.Dead {
			r.drawEnemy(e, g.Options.Colorblind)
		}
	}
	for _, p := range g.Powerups {
		if !p.Dead {
			r.drawPowerup(g, p)
		}
	}
	for _, b := range g.Bullets {
		if !b.Dead {
			r.drawBullet(g, b)
		}
	}
	for _, s := range g.Ships {
		r.drawShip(g, s)
	}
	r.Flush()
}

func (r *Renderer) drawShip(g *game.Game, s *game.Ship) {
	if s.State != game.ShipActive {
		return
	}
	pal := shipSpritePalette(s, g.Options.Colorblind)
	if s.InvulnT > 0 {
		// Blink while invulnerable so players read it as a state, not a bug.
		a := float32(0.35 + 0.65*math.Abs(math.Sin(g.Time*12)))
		for i := range pal {
			pal[i].A = a
		}
	}
	r.drawSprite(shipSprite, s.X, s.Y, pal)
	// Engine flame trails below the nozzle, animated per-pilot.
	f := 6 + 4*math.Abs(math.Sin(g.Time*31+float64(s.ID)*2.1))
	r.Quad(s.X-3, s.Y+float64(shipSprite.H)*spritePx/2-2, 6, f, colFlame)
}

// drawSprite stamps pixel-art s centered at (cx, cy), one quad per run of
// same-role pixels, at spritePx world units per art pixel.
func (r *Renderer) drawSprite(s *Sprite, cx, cy float64, pal spritePalette) {
	x0 := cx - float64(s.W)*spritePx/2
	y0 := cy - float64(s.H)*spritePx/2
	for _, run := range s.runs {
		r.Quad(
			x0+float64(run.X0)*spritePx,
			y0+float64(run.Row)*spritePx,
			float64(run.X1-run.X0+1)*spritePx,
			spritePx,
			pal[run.Role],
		)
	}
}

func (r *Renderer) drawEnemy(e *game.Enemy, cb bool) {
	r.drawSprite(spriteFor(e.Type), e.X, e.Y, enemySpritePalette(e, cb))
}

// drawPowerup stamps a powerup icon with a gentle pulse so it reads as
// something grabbable against the busy playfield.
func (r *Renderer) drawPowerup(g *game.Game, p *game.Powerup) {
	pal := powerupSpritePalette(p.Type, g.Options.Colorblind)
	a := float32(0.8 + 0.2*math.Sin(g.Time*6+float64(p.ID)))
	for i := range pal {
		pal[i].A = a
	}
	r.drawSprite(powerupSpriteFor(p.Type), p.X, p.Y, pal)
}

// drawBullet colors player shots after the firing pilot's identity, so a
// bullet always reads as belonging to its ship — and to its HUD color.
func (r *Renderer) drawBullet(g *game.Game, b *game.Bullet) {
	if b.FromEnemy {
		r.Quad(b.X-2.5, b.Y-4, 5, 8, enemyBulletColor(g.Options.Colorblind))
		return
	}
	s := shipByID(g, b.Owner)
	if s == nil {
		return // orphaned shot: no owner identity to color it with
	}
	c := bulletColor(s, g.Options.Colorblind)
	if b.Homing {
		r.drawMissile(b, c)
		return
	}
	r.Quad(b.X-2, b.Y-6, 4, 12, c)
}

// drawMissile draws a homing missile as a triangle pointing along its
// velocity, so it reads as a rocket in flight rather than a dot.
func (r *Renderer) drawMissile(b *game.Bullet, c Color) {
	m := math.Hypot(b.VX, b.VY)
	if m < 1e-6 {
		r.Quad(b.X-3, b.Y-3, 6, 6, c)
		return
	}
	dx, dy := b.VX/m, b.VY/m // unit velocity
	px, py := -dy, dx        // perpendicular
	r.Triangle(
		b.X+dx*8, b.Y+dy*8,
		b.X-dx*6+px*5, b.Y-dy*6+py*5,
		b.X-dx*6-px*5, b.Y-dy*6-py*5,
		c)
}
