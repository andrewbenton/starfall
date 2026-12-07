//go:build js && wasm

// Command web is the browser entry point. It maps keyboard events onto
// simulation inputs and actions, runs the fixed-step game loop off
// requestAnimationFrame, and draws through internal/render.
package main

import (
	"encoding/json"
	"math"
	"syscall/js"
	"time"

	"starfall/internal/audio"
	"starfall/internal/game"
	"starfall/internal/render"
)

var (
	g     *game.Game
	rnd   *render.Renderer
	hud   *render.HUD
	stars *render.Starfield

	keys = map[string]bool{}
	acc  float64
	last = -1.0

	frameCount int64 // incremented once per animation frame; read by tests
	fpsNow     int   // windowed frames-per-second measurement; read by tests

	snd *audio.Engine // nil when the platform has no Web Audio

	// Shot counters edge-detected for sound effects (see installLoop).
	lastFriendlyShot int
	lastEnemyShot    int
	lastPickup       int
)

// gameKeys are the key codes the game consumes. They get preventDefault so
// the page never scrolls or activates focus rings mid-fight.
var gameKeys = map[string]bool{
	"KeyW": true, "KeyA": true, "KeyS": true, "KeyD": true, "KeyF": true,
	"Space": true, "Enter": true, "Period": true,
	"ArrowUp": true, "ArrowDown": true, "ArrowLeft": true, "ArrowRight": true,
	"KeyP": true, "Escape": true, "KeyR": true, "KeyM": true,
	"Digit0": true, "Digit1": true, "Digit2": true, "Digit3": true,
	"Digit4":  true,
	"Numpad0": true, "Numpad1": true, "Numpad2": true, "Numpad3": true,
	"Numpad4": true,
}

func main() {
	doc := js.Global().Get("document")
	glCanvas := doc.Call("getElementById", "gl")
	hudCanvas := doc.Call("getElementById", "hud")
	if glCanvas.IsUndefined() || glCanvas.IsNull() ||
		hudCanvas.IsUndefined() || hudCanvas.IsNull() {
		panic("canvas elements not found")
	}

	var err error
	rnd, err = render.New(glCanvas)
	if err != nil {
		showFatal(doc, "WebGL init failed: "+err.Error())
		return
	}
	hud, err = render.NewHUD(hudCanvas)
	if err != nil {
		showFatal(doc, "2D canvas init failed: "+err.Error())
		return
	}

	g = game.NewGame(time.Now().UnixNano())
	loadOptions()
	// Audio is optional: without a Web Audio device the game plays silently.
	if e, err := audio.New(); err == nil {
		snd = e
		applyVolumes()
	}
	stars = render.NewStarfield(110)

	installTestBridge()
	installKeys(doc)
	installPointer(doc)
	installLoop()

	// Keep the Go runtime (and the wasm instance) alive.
	select {}
}

func showFatal(doc js.Value, msg string) {
	boot := doc.Call("getElementById", "boot")
	if !boot.IsUndefined() && !boot.IsNull() {
		boot.Set("textContent", msg)
	}
}

func installKeys(doc js.Value) {
	keyHandler := func(down bool) js.Func {
		return js.FuncOf(func(this js.Value, args []js.Value) interface{} {
			e := args[0]
			// Ctrl/Cmd/Alt chords belong to the browser, not the game: skip
			// them entirely so shortcuts like reload, print, and save keep
			// working mid-match instead of being swallowed by preventDefault.
			// Shift is deliberately not filtered: it never shadows a browser
			// shortcut on its own.
			if e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool() || e.Get("altKey").Bool() {
				if !down {
					// A movement key may have been held when the chord began,
					// and its keyup arrives with the modifier still flagged.
					// Clear it anyway, or the ship would drift until blur.
					keys[e.Get("code").String()] = false
				}
				return nil
			}
			code := e.Get("code").String()
			if gameKeys[code] {
				e.Call("preventDefault")
			}
			if e.Get("repeat").Bool() {
				return nil
			}
			keys[code] = down
			if down {
				if snd != nil {
					snd.Ensure() // browsers only allow audio after a gesture
				}
				handlePress(code)
			}
			return nil
		})
	}
	down := keyHandler(true)
	up := keyHandler(false)
	doc.Call("addEventListener", "keydown", down)
	doc.Call("addEventListener", "keyup", up)

	// Releasing focus must not leave keys stuck down.
	blur := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		for k := range keys {
			keys[k] = false
		}
		return nil
	})
	js.Global().Call("addEventListener", "blur", blur)
}

// installPointer wires the on-screen game-over buttons. The HUD canvas is
// pointer-events:none, so clicks fall through to the WebGL canvas beneath; we
// listen there and map client coordinates back into world space with the same
// 800:900 normalize-and-scale the HUD draws with.
func installPointer(doc js.Value) {
	gl := doc.Call("getElementById", "gl")
	if gl.IsUndefined() || gl.IsNull() {
		return
	}
	click := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		e := args[0]
		if snd != nil {
			snd.Ensure()
		}
		if g == nil || g.State != game.StateGameOver {
			return nil
		}
		rect := gl.Call("getBoundingClientRect")
		wx, wy := render.WorldFromClient(
			e.Get("clientX").Float(), e.Get("clientY").Float(),
			rect.Get("left").Float(), rect.Get("top").Float(),
			rect.Get("width").Float(), rect.Get("height").Float())
		bx, by, bw, bh := render.RestartButtonRect()
		if render.PointInRect(wx, wy, bx, by, bw, bh) {
			g.HandleAction(game.ActionRestart)
		}
		return nil
	})
	gl.Call("addEventListener", "click", click)
}

// handlePress maps a discrete keypress onto a game action for the current
// state. Held keys are read separately by readInputs.
func handlePress(code string) {
	switch g.State {
	case game.StateMenu:
		switch code {
		case "Digit1", "Numpad1":
			g.HandleAction(game.ActionSelectSingle)
		case "Digit2", "Numpad2":
			g.HandleAction(game.ActionSelectSolo)
		case "Digit3", "Numpad3":
			g.HandleAction(game.ActionSelectTwoPlayer)
		case "Digit4", "Numpad4":
			g.HandleAction(game.ActionOptions)
		}
	case game.StateDifficulty:
		switch code {
		case "Digit1", "Numpad1":
			g.HandleAction(game.ActionSelectEasy)
		case "Digit2", "Numpad2":
			g.HandleAction(game.ActionSelectMedium)
		case "Digit3", "Numpad3":
			g.HandleAction(game.ActionSelectHard)
		case "Digit0", "Numpad0", "Escape":
			g.HandleAction(game.ActionBackToMenu)
		}
	case game.StateOptions:
		// Both key clusters navigate: the options screen is single-user.
		switch code {
		case "KeyW", "ArrowUp":
			g.HandleAction(game.ActionOptPrev)
		case "KeyS", "ArrowDown":
			g.HandleAction(game.ActionOptNext)
		case "KeyA", "ArrowLeft":
			g.HandleAction(game.ActionOptDec)
		case "KeyD", "ArrowRight":
			g.HandleAction(game.ActionOptInc)
		case "Digit0", "Numpad0", "Escape":
			g.HandleAction(game.ActionBackToMenu)
		}
		saveOptions()  // persist on every press, including leaving the screen
		applyVolumes() // volume changes take effect immediately
	case game.StatePlaying:
		if code == "KeyP" || code == "Escape" {
			g.HandleAction(game.ActionPause)
		}
	case game.StatePaused:
		// The pause menu: resume, open the options screen, or quit the
		// match back to the main menu.
		switch code {
		case "KeyP", "Escape":
			g.HandleAction(game.ActionPause)
		case "Digit2", "Numpad2":
			g.HandleAction(game.ActionOptions)
		case "Digit3", "Numpad3":
			g.HandleAction(game.ActionBackToMenu)
		}
	case game.StateGameOver:
		switch code {
		case "KeyR":
			g.HandleAction(game.ActionRestart)
		case "KeyM", "Escape":
			g.HandleAction(game.ActionBackToMenu)
		}
	}
}

func readInputs() (game.Input, game.Input) {
	in1 := game.Input{
		Left: keys["KeyA"], Right: keys["KeyD"],
		Up: keys["KeyW"], Down: keys["KeyS"],
		Fire: keys["Space"] || keys["KeyF"],
	}
	in2 := game.Input{
		Left: keys["ArrowLeft"], Right: keys["ArrowRight"],
		Up: keys["ArrowUp"], Down: keys["ArrowDown"],
		Fire: keys["Enter"] || keys["Period"],
	}
	return in1, in2
}

func installLoop() {
	perf := js.Global().Get("performance")
	var loop js.Func     // declared first so the closure can reschedule itself
	lastDraw := -1.0     // wall time of the last rendered frame (frame-rate cap)
	var fpsFrames int    // frames rendered in the current measurement window
	var fpsClock float64 // simulated seconds in the current window
	loop = js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		now := perf.Call("now").Float() / 1000
		if last < 0 {
			last = now
		}
		// Frame-rate cap: skip this animation frame when the last rendered
		// frame is too recent. `last` is deliberately not advanced, so the
		// skipped time folds into the next frame's dt and the fixed-step
		// accumulator keeps the simulation real-time. The threshold carries
		// a 10% tolerance: when the cap equals the display's refresh rate,
		// vsync jitter puts intervals a hair under 1/cap, and skipping on
		// those made a 60 cap run at ~40 on a 60Hz display (and 120 at ~70
		// on 120Hz). The grace lets cap == refresh run at full speed while
		// caps meaningfully below the refresh rate still bind.
		if fpsCap := g.Options.MaxFPS; fpsCap > 0 {
			if lastDraw >= 0 && now-lastDraw < 0.9/float64(fpsCap) {
				js.Global().Call("requestAnimationFrame", loop)
				return nil
			}
		}
		lastDraw = now
		dt := now - last
		last = now
		if dt > 0.1 {
			dt = 0.1 // returning from a hidden tab: do not spiral
		}
		acc += dt
		in1, in2 := readInputs()
		for acc >= game.TickDT {
			g.Update(game.TickDT, in1, in2)
			acc -= game.TickDT
		}

		// Sound: shot effects edge-detected from the sim's cumulative
		// counters, thruster hums following each human pilot's movement,
		// music ducked while paused.
		if snd != nil {
			if g.PlayerShotsFired > lastFriendlyShot {
				lastFriendlyShot = g.PlayerShotsFired
				snd.FriendlyShot()
			}
			if g.EnemyShotsFired > lastEnemyShot {
				lastEnemyShot = g.EnemyShotsFired
				snd.EnemyShot()
			}
			if g.PowerupPickups > lastPickup {
				lastPickup = g.PowerupPickups
				snd.Pickup()
			}
			moving := func(in game.Input) bool {
				return in.Left || in.Right || in.Up || in.Down
			}
			playing := g.State == game.StatePlaying
			p1 := len(g.Ships) > 0 && g.Ships[0].State == game.ShipActive
			p2 := g.Mode == game.ModeTwoPlayer && len(g.Ships) > 1 &&
				g.Ships[1].State == game.ShipActive
			snd.Thruster(0, playing && p1 && moving(in1))
			snd.Thruster(1, playing && p2 && moving(in2))
			snd.SetPaused(g.MusicDucked())
			snd.Tick()
		}

		// Windowed FPS measurement; the HUD shows it when the option is on.
		fpsFrames++
		fpsClock += dt
		if fpsClock >= 0.5 {
			fpsNow = int(math.Round(float64(fpsFrames) / fpsClock))
			fpsFrames, fpsClock = 0, 0
		}

		stars.Update(dt)
		rnd.Fit()
		hud.Fit()
		rnd.DrawGame(g, stars)
		render.DrawHUD(hud, g, fpsNow)

		frameCount++
		js.Global().Call("requestAnimationFrame", loop)
		return nil
	})
	js.Global().Call("requestAnimationFrame", loop)
}

// installTestBridge exposes a small read-only window.__starfall object so the
// Playwright integration tests can assert the game booted, the render loop is
// running, and keyboard input changes simulation state. It never mutates game
// state, so it cannot affect determinism, and it is harmless in production.
func installTestBridge() {
	bridge := js.Global().Get("Object").New()
	expose := func(name string, fn func() interface{}) {
		bridge.Set(name, js.FuncOf(func(this js.Value, args []js.Value) interface{} {
			return fn()
		}))
	}

	expose("ready", func() interface{} { return true })
	expose("state", func() interface{} { return g.State.String() })
	expose("mode", func() interface{} {
		switch g.Mode {
		case game.ModeTwoPlayer:
			return "two-player"
		case game.ModeSolo:
			return "solo"
		}
		return "single"
	})
	expose("wave", func() interface{} { return g.Wave })
	expose("stage", func() interface{} { return game.Stage(g.Wave) })
	expose("frame", func() interface{} { return frameCount })
	expose("fps", func() interface{} { return fpsNow })
	expose("maxFPS", func() interface{} { return g.Options.MaxFPS })
	expose("showFPS", func() interface{} { return g.Options.ShowFPS })
	expose("colorblind", func() interface{} { return g.Options.Colorblind })
	expose("musicVol", func() interface{} { return g.Options.MusicVol })
	expose("sfxVol", func() interface{} { return g.Options.SfxVol })
	expose("audioState", func() interface{} {
		if snd == nil {
			return "none"
		}
		return snd.State()
	})
	expose("optCursor", func() interface{} { return g.OptCursor() })
	expose("checksum", func() interface{} { return g.Checksum() })
	expose("enemyCount", func() interface{} { return len(g.Enemies) })
	expose("bulletCount", func() interface{} { return len(g.Bullets) })
	expose("powerupCount", func() interface{} { return len(g.Powerups) })
	expose("ships", func() interface{} {
		arr := js.Global().Get("Array").New()
		for i, s := range g.Ships {
			o := js.Global().Get("Object").New()
			o.Set("id", s.ID)
			o.Set("isCPU", s.IsCPU)
			o.Set("x", s.X)
			o.Set("y", s.Y)
			o.Set("lives", s.Lives)
			o.Set("score", s.Score)
			o.Set("multi", s.MultiLevel)
			o.Set("spread", s.SpreadLevel)
			o.Set("missile", s.MissileLevel)
			o.Set("speed", s.SpeedLevel)
			arr.SetIndex(i, o)
		}
		return arr
	})

	js.Global().Set("__starfall", bridge)
}

// optionsKey is the localStorage slot for persisted options.
const optionsKey = "starfall.options.v1"

// savedOptions mirrors game.Options for the JSON wire format. The volume
// fields are pointers so an absent value (a save written before volumes
// existed) keeps the default instead of reading as "off".
type savedOptions struct {
	MaxFPS     int  `json:"maxFPS"`
	ShowFPS    bool `json:"showFPS"`
	Colorblind bool `json:"colorblind"`
	MusicVol   *int `json:"musicVol,omitempty"`
	SfxVol     *int `json:"sfxVol,omitempty"`
}

// loadOptions restores persisted settings, if any. Missing or invalid data
// leaves the defaults in place.
func loadOptions() {
	raw, ok := storageGet(optionsKey)
	if !ok {
		return
	}
	var so savedOptions
	if json.Unmarshal([]byte(raw), &so) != nil {
		return
	}
	if !game.ValidMaxFPS(so.MaxFPS) {
		so.MaxFPS = 0
	}
	opts := game.DefaultOptions()
	opts.MaxFPS, opts.ShowFPS, opts.Colorblind = so.MaxFPS, so.ShowFPS, so.Colorblind
	if so.MusicVol != nil && game.ValidVol(*so.MusicVol) {
		opts.MusicVol = *so.MusicVol
	}
	if so.SfxVol != nil && game.ValidVol(*so.SfxVol) {
		opts.SfxVol = *so.SfxVol
	}
	g.Options = opts
}

// saveOptions persists the current settings. Failures (private mode,
// sandboxed frames) are ignored — options simply do not stick.
func saveOptions() {
	raw, err := json.Marshal(savedOptions{
		MaxFPS:     g.Options.MaxFPS,
		ShowFPS:    g.Options.ShowFPS,
		Colorblind: g.Options.Colorblind,
		MusicVol:   &g.Options.MusicVol,
		SfxVol:     &g.Options.SfxVol,
	})
	if err != nil {
		return
	}
	storageSet(optionsKey, string(raw))
}

// applyVolumes pushes the current option levels into the audio engine.
func applyVolumes() {
	if snd == nil {
		return
	}
	snd.SetMusicVol(g.Options.MusicVol)
	snd.SetSfxVol(g.Options.SfxVol)
}

// storageGet reads a localStorage value. localStorage access can throw in
// sandboxed contexts, so it is wrapped in a recover; ok is false whenever
// the value is unavailable.
func storageGet(key string) (s string, ok bool) {
	defer func() {
		if recover() != nil {
			s, ok = "", false
		}
	}()
	ls := js.Global().Get("localStorage")
	if ls.IsUndefined() || ls.IsNull() {
		return "", false
	}
	v := ls.Call("getItem", key)
	if v.IsUndefined() || v.IsNull() {
		return "", false
	}
	return v.String(), true
}

// storageSet writes a localStorage value, ignoring any failure.
func storageSet(key, val string) {
	defer func() { recover() }()
	ls := js.Global().Get("localStorage")
	if ls.IsUndefined() || ls.IsNull() {
		return
	}
	ls.Call("setItem", key, val)
}
