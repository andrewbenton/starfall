//go:build js && wasm

package render

import (
	"fmt"
	"strings"
	"syscall/js"

	"starfall/internal/game"
)

// Text alignment for HUD.Text.
const (
	AlignLeft = iota
	AlignCenter
	AlignRight
)

// HUD draws text and simple overlays on a second, transparent 2D-canvas
// layer stacked over the WebGL canvas. Coordinates are world units; the
// canvas transform maps them onto device pixels.
type HUD struct {
	canvas js.Value
	ctx    js.Value
}

// NewHUD binds to the given canvas element and returns its 2D context.
func NewHUD(canvas js.Value) (*HUD, error) {
	ctx := canvas.Call("getContext", "2d")
	if ctx.IsUndefined() || ctx.IsNull() {
		return nil, fmt.Errorf("2d context unavailable")
	}
	return &HUD{canvas: canvas, ctx: ctx}, nil
}

// Fit matches the HUD canvas pixel size to the GL canvas (same CSS box).
func (h *HUD) Fit() {
	dpr := js.Global().Get("devicePixelRatio").Float()
	if dpr <= 0 {
		dpr = 1
	}
	cw := h.canvas.Get("clientWidth").Float()
	ch := h.canvas.Get("clientHeight").Float()
	if cw <= 0 || ch <= 0 {
		return
	}
	w, hh := int(cw*dpr), int(ch*dpr)
	if h.canvas.Get("width").Int() != w {
		h.canvas.Set("width", w)
	}
	if h.canvas.Get("height").Int() != hh {
		h.canvas.Set("height", hh)
	}
}

// Begin clears the layer and switches to world coordinates.
func (h *HUD) Begin() {
	w := h.canvas.Get("width").Float()
	hh := h.canvas.Get("height").Float()
	h.ctx.Call("setTransform", 1, 0, 0, 1, 0, 0)
	h.ctx.Call("clearRect", 0, 0, w, hh)
	s := w / game.WorldWidth
	h.ctx.Call("setTransform", s, 0, 0, s, 0, 0)
}

// Font sets the text font; px is in world units.
func (h *HUD) Font(px float64, bold bool) {
	weight := ""
	if bold {
		weight = "bold "
	}
	h.ctx.Set("font", fmt.Sprintf("%s%.0fpx 'Courier New', monospace", weight, px))
}

// SetColor sets the fill style for subsequent text and rects.
func (h *HUD) SetColor(r, g, b, a float64) {
	h.ctx.Set("fillStyle", fmt.Sprintf("rgba(%d,%d,%d,%.3f)",
		int(r*255), int(g*255), int(b*255), a))
}

// Text draws s at (x,y) in world coordinates with the given alignment.
func (h *HUD) Text(x, y float64, s string, align int) {
	switch align {
	case AlignCenter:
		h.ctx.Set("textAlign", "center")
	case AlignRight:
		h.ctx.Set("textAlign", "right")
	default:
		h.ctx.Set("textAlign", "left")
	}
	h.ctx.Call("fillText", s, x, y)
}

// Rect fills an axis-aligned rectangle in world coordinates.
func (h *HUD) Rect(x, y, w, ht float64) {
	h.ctx.Call("fillRect", x, y, w, ht)
}

// DrawHUD paints the whole interface for the current game state. fps is the
// measured frames-per-second readout, drawn while playing when the option is
// enabled.
func DrawHUD(h *HUD, g *game.Game, fps int) {
	h.Begin()
	switch g.State {
	case game.StateMenu:
		drawMenu(h)
	case game.StateDifficulty:
		drawDifficulty(h)
	case game.StateOptions:
		drawOptions(h, g)
	case game.StateGameOver:
		drawGameOver(h, g)
	default: // playing, wave clear, paused
		drawPlayfield(h, g, fps)
	}
}

// powerLabel renders a ship's active powerup levels ("M2 S1 H1 T1":
// multi-shot, spread, homing, thrust/speed); empty when the ship carries
// none. Levels reset when the ship is hit, so this is a readout of the
// current stack.
func powerLabel(s *game.Ship) string {
	var parts []string
	if s.MultiLevel > 0 {
		parts = append(parts, fmt.Sprintf("M%d", s.MultiLevel))
	}
	if s.SpreadLevel > 0 {
		parts = append(parts, fmt.Sprintf("S%d", s.SpreadLevel))
	}
	if s.MissileLevel > 0 {
		parts = append(parts, fmt.Sprintf("H%d", s.MissileLevel))
	}
	if s.SpeedLevel > 0 {
		parts = append(parts, fmt.Sprintf("T%d", s.SpeedLevel))
	}
	return strings.Join(parts, " ")
}

func drawPlayfield(h *HUD, g *game.Game, fps int) {
	h.Font(26, true)
	for _, s := range g.Ships {
		// Score text, life pips, and the ship itself share one hue, so the
		// HUD reads as an extension of each pilot's identity.
		c := shipColor(s, g.Options.Colorblind)
		h.SetColor(float64(c.R), float64(c.G), float64(c.B), 1)
		line := fmt.Sprintf("%s %06d", ShipLabel(g, s), s.Score)
		if s.ID == 0 {
			h.Text(24, 38, line, AlignLeft)
		} else {
			h.Text(776, 38, line, AlignRight)
		}
		// Lives as pips under the score line.
		if s.State == game.ShipEliminated {
			h.Font(15, false)
			h.SetColor(0.55, 0.58, 0.7, 1)
			if s.ID == 0 {
				h.Text(24, 62, "ELIMINATED", AlignLeft)
			} else {
				h.Text(776, 62, "ELIMINATED", AlignRight)
			}
			h.Font(26, true)
			continue
		}
		h.SetColor(float64(c.R), float64(c.G), float64(c.B), 1)
		for i := 0; i < s.Lives; i++ {
			if s.ID == 0 {
				h.Rect(24+float64(i)*18, 50, 12, 12)
			} else {
				h.Rect(764-float64(i)*18, 50, 12, 12)
			}
		}
		// Active weapon powerup levels, under the pips.
		if lbl := powerLabel(s); lbl != "" {
			h.Font(15, false)
			h.SetColor(float64(c.R), float64(c.G), float64(c.B), 0.85)
			if s.ID == 0 {
				h.Text(24, 82, lbl, AlignLeft)
			} else {
				h.Text(776, 82, lbl, AlignRight)
			}
			h.Font(26, true)
		}
	}

	if game.IsBossWave(g.Wave) {
		h.Font(22, true)
		h.SetColor(1, 0.5, 0.45, 1)
		h.Text(400, 38, "BOSS WAVE", AlignCenter)
	} else {
		h.Font(22, false)
		h.SetColor(0.62, 0.70, 0.92, 1)
		h.Text(400, 38, fmt.Sprintf("WAVE %d", g.Wave), AlignCenter)
	}
	if g.Mode == game.ModeSingle {
		h.Font(16, false)
		h.SetColor(0.55, 0.60, 0.78, 1)
		h.Text(400, 62, "CPU: "+g.Difficulty.String(), AlignCenter)
	}
	if b := stageBoss(g); b != nil {
		drawBossBar(h, b)
	}

	if g.State == game.StateWaveClear {
		h.Font(52, true)
		h.SetColor(0.55, 1, 0.75, 1)
		h.Text(400, 430, "WAVE CLEARED!", AlignCenter)
		h.Font(22, false)
		h.SetColor(0.7, 0.8, 1, 1)
		h.Text(400, 478, "GET READY", AlignCenter)
	}
	if g.State == game.StatePaused {
		h.SetColor(0, 0, 0, 0.55)
		h.Rect(0, 0, game.WorldWidth, game.WorldHeight)
		h.Font(60, true)
		h.SetColor(0.85, 0.9, 1, 1)
		h.Text(400, 320, "PAUSED", AlignCenter)

		// Pause menu rows use the same aligned columns as the main menu:
		// number + selection on the left, hint on the right.
		items := []struct{ num, label, desc string }{
			{"1", "RESUME", "P or ESC"},
			{"2", "OPTIONS", "adjust settings"},
			{"3", "QUIT TO MENU", "end this match"},
		}
		for i, it := range items {
			y := 460 + float64(i)*56
			h.Font(30, true)
			h.SetColor(0.55, 0.78, 1, 1)
			h.Text(150, y, it.num, AlignLeft)
			h.SetColor(0.85, 0.9, 1, 1)
			h.Text(190, y, it.label, AlignLeft)
			h.Font(18, false)
			h.SetColor(0.5, 0.55, 0.72, 1)
			h.Text(470, y, it.desc, AlignLeft)
		}
	}

	if g.Options.ShowFPS && fps > 0 {
		h.Font(16, false)
		h.SetColor(0.55, 0.60, 0.78, 1)
		h.Text(776, 878, fmt.Sprintf("%d FPS", fps), AlignRight)
	}
}

func drawMenu(h *HUD) {
	h.Font(92, true)
	h.SetColor(0.55, 0.78, 1, 1)
	h.Text(400, 280, "STARFALL", AlignCenter)
	h.Font(20, false)
	h.SetColor(0.52, 0.58, 0.78, 1)
	h.Text(400, 330, "a galaga-like in go + webgl, no engine", AlignCenter)

	// Menu rows form aligned columns: number + selection on the left,
	// explanation on the right, so the list scans like a table instead of
	// a stack of centered slogans.
	items := []struct{ num, label, desc string }{
		{"1", "SINGLE PLAYER", "Duel the CPU rival"},
		{"2", "SOLO", "No opponent — just the swarm"},
		{"3", "TWO PLAYERS", "Shared keyboard"},
		{"4", "OPTIONS", "Video & accessibility"},
	}
	for i, it := range items {
		y := 480 + float64(i)*52
		h.Font(30, true)
		h.SetColor(0.55, 0.78, 1, 1)
		h.Text(150, y, it.num, AlignLeft)
		h.SetColor(0.85, 0.9, 1, 1)
		h.Text(190, y, it.label, AlignLeft)
		h.Font(18, false)
		h.SetColor(0.5, 0.55, 0.72, 1)
		h.Text(470, y, it.desc, AlignLeft)
	}

	h.Font(17, false)
	h.SetColor(0.5, 0.55, 0.72, 1)
	h.Text(400, 812, "P1: WASD + SPACE/F      P2: ARROWS + ENTER/.", AlignCenter)
}

func drawDifficulty(h *HUD) {
	h.Font(46, true)
	h.SetColor(0.55, 0.78, 1, 1)
	h.Text(400, 300, "SELECT DIFFICULTY", AlignCenter)

	// Same column layout as the main menu: number + selection, then
	// explanation.
	items := []struct{ num, label, desc string }{
		{"1", "EASY", "a distracted rival"},
		{"2", "MEDIUM", "a sharp shooter"},
		{"3", "HARD", "an elite pilot"},
	}
	for i, it := range items {
		y := 410 + float64(i)*48
		h.Font(26, false)
		h.SetColor(0.55, 0.78, 1, 1)
		h.Text(150, y, it.num, AlignLeft)
		h.SetColor(0.85, 0.9, 1, 1)
		h.Text(190, y, it.label, AlignLeft)
		h.Font(18, false)
		h.SetColor(0.5, 0.55, 0.72, 1)
		h.Text(470, y, it.desc, AlignLeft)
	}

	h.Font(18, false)
	h.SetColor(0.5, 0.55, 0.72, 1)
	h.Text(400, 600, "0 / ESC - BACK", AlignCenter)
}

// drawOptions paints the options screen: five rows with a cursor, adjusted
// with the same keys that fly the ships (WASD or arrows).
func drawOptions(h *HUD, g *game.Game) {
	h.Font(46, true)
	h.SetColor(0.55, 0.78, 1, 1)
	h.Text(400, 260, "OPTIONS", AlignCenter)

	// Each row is three aligned columns (cursor, label, value) plus a
	// dim explanation line beneath, so changes read as a settings table.
	rows := []struct{ label, value, desc string }{
		{"MAX FRAME RATE", maxFPSLabel(g.Options.MaxFPS), "Caps rendering; the sim stays real-time"},
		{"FPS COUNTER", onOffLabel(g.Options.ShowFPS), "Shows measured frames per second"},
		{"COLORBLIND PALETTE", onOffLabel(g.Options.Colorblind), "Colorblind-safe gameplay colors"},
		{"MUSIC VOLUME", volLabel(g.Options.MusicVol), "Background music level"},
		{"SFX VOLUME", volLabel(g.Options.SfxVol), "Shots and thrusters level"},
	}
	for i, row := range rows {
		y := 380 + float64(i)*72
		h.Font(26, false)
		if i == g.OptCursor() {
			h.SetColor(0.55, 0.78, 1, 1)
			h.Text(150, y, ">", AlignLeft)
		} else {
			h.SetColor(0.62, 0.67, 0.82, 1)
		}
		h.Text(190, y, row.label, AlignLeft)
		h.Text(650, y, row.value, AlignLeft)
		h.Font(16, false)
		h.SetColor(0.5, 0.55, 0.72, 1)
		h.Text(190, y+24, row.desc, AlignLeft)
	}

	h.Font(17, false)
	h.SetColor(0.5, 0.55, 0.72, 1)
	h.Text(400, 760, "W/S or UP/DOWN - SELECT      A/D or LEFT/RIGHT - CHANGE", AlignCenter)
	h.Text(400, 812, "0 / ESC - BACK", AlignCenter)
}

func maxFPSLabel(fps int) string {
	if fps == 0 {
		return "OFF"
	}
	return fmt.Sprintf("%d", fps)
}

func onOffLabel(on bool) string {
	if on {
		return "ON"
	}
	return "OFF"
}

// stageBoss returns the live stage finale boss of the current wave, or nil.
func stageBoss(g *game.Game) *game.Enemy {
	for _, e := range g.Enemies {
		if e.Type == game.EnemyStageBoss && !e.Dead {
			return e
		}
	}
	return nil
}

// drawBossBar paints the stage boss's health bar under the wave banner.
func drawBossBar(h *HUD, b *game.Enemy) {
	const bw, bh = 360.0, 10.0
	x0 := (game.WorldWidth - bw) / 2
	y0 := 74.0
	h.SetColor(0.12, 0.08, 0.16, 0.9)
	h.Rect(x0-2, y0-2, bw+4, bh+4)
	h.SetColor(0.78, 0.12, 0.22, 1)
	if frac := float64(b.HP) / float64(b.MaxHP); frac > 0 {
		h.Rect(x0, y0, bw*frac, bh)
	}
}

// volLabel names a volume level index (game.VolChoices: off, low, full).
func volLabel(v int) string {
	switch v {
	case 0:
		return "OFF"
	case 1:
		return "LOW"
	default:
		return "FULL"
	}
}

// drawRestartButton paints the clickable RESTART button shown on the game-over
// screen. Its rectangle comes from RestartButtonRect so the input layer's
// hit-testing always matches exactly what is drawn.
func drawRestartButton(h *HUD) {
	bx, by, bw, bh := RestartButtonRect()
	h.SetColor(0.10, 0.16, 0.34, 0.95)
	h.Rect(bx, by, bw, bh)
	h.SetColor(0.55, 0.78, 1, 1)
	const edge = 3
	h.Rect(bx, by, bw, edge)
	h.Rect(bx, by+bh-edge, bw, edge)
	h.Rect(bx, by, edge, bh)
	h.Rect(bx+bw-edge, by, edge, bh)
	h.Font(30, true)
	h.SetColor(0.88, 0.94, 1, 1)
	h.Text(bx+bw/2, by+bh/2+10, "RESTART", AlignCenter)
}

func drawGameOver(h *HUD, g *game.Game) {
	h.Font(64, true)
	h.SetColor(1, 0.45, 0.45, 1)
	h.Text(400, 260, "GAME OVER", AlignCenter)

	st := g.Standings()
	h.Font(28, false)
	for i, s := range st {
		c := shipColor(s, g.Options.Colorblind)
		h.SetColor(float64(c.R), float64(c.G), float64(c.B), 1)
		line := fmt.Sprintf("%d.  %s   %06d PTS   %d KILLS", i+1, ShipLabel(g, s), s.Score, s.Kills)
		h.Text(400, 380+float64(i)*48, line, AlignCenter)
	}

	// Solo has no rival to declare over: WinnerLine is empty and the banner
	// is skipped entirely.
	if banner := WinnerLine(g); banner != "" {
		h.Font(34, true)
		if banner == "DEAD HEAT" {
			h.SetColor(0.8, 0.85, 1, 1)
		} else {
			h.SetColor(1, 0.85, 0.3, 1)
		}
		h.Text(400, 540, banner, AlignCenter)
	}

	drawRestartButton(h)

	h.Font(20, false)
	h.SetColor(0.5, 0.55, 0.72, 1)
	h.Text(400, 812, "R - REMATCH        M / ESC - MENU", AlignCenter)
}
