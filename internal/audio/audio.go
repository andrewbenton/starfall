//go:build js && wasm

// Package audio synthesizes every sound in the game with the Web Audio API:
// a lookahead-scheduled chiptune loop for the background, plus short
// synthesized effects for shots and thrusters. There are no asset files and
// no platform audio dependencies — just oscillators, noise, and gain
// envelopes. The engine never touches simulation state; its randomness is
// confined to presentation (shot pitch wobble, hat placement).
package audio

import (
	"fmt"
	"math/rand"
	"syscall/js"
	"unsafe"
)

// Volume levels mirror the indices of game.VolChoices.
const (
	VolOff  = 0
	VolLow  = 1
	VolFull = 2
)

// Bus gains per volume level. Music sits under the effects; note envelopes
// are multiplied by these.
var (
	musicGains = [3]float64{0, 0.22, 0.5}
	sfxGains   = [3]float64{0, 0.4, 1.0}
)

// Music sequencer constants: 16th notes at 150 BPM, four bars of
// Am–F–C–G, the timeless shmup progression.
const (
	stepsPerBar = 16
	bars        = 4
	stepsTotal  = stepsPerBar * bars
	stepDur     = 0.1  // seconds per 16th note (150 BPM)
	lookahead   = 0.15 // seconds of music scheduled ahead of the clock
)

// chords holds each bar's triad in Hz: bass plays the root an octave down,
// the lead arpeggiates the triad two octaves up.
var chords = [bars][3]float64{
	{110.00, 130.81, 164.81}, // Am
	{87.31, 110.00, 130.81},  // F
	{130.81, 164.81, 196.00}, // C
	{98.00, 123.47, 146.83},  // G
}

// Engine owns the audio graph. Create it once; the AudioContext may start
// suspended — browsers only allow sound after a user gesture — so call
// Ensure from input handlers and Tick from the game loop.
type Engine struct {
	ctx    js.Value // AudioContext
	master js.Value // master gain -> destination
	music  js.Value // music bus
	sfx    js.Value // effects bus
	noise  js.Value // shared white-noise buffer

	ready    bool // Ensure has run at least once
	musicVol int
	sfxVol   int
	paused   bool // music ducked (game paused)

	nextNote float64 // context time of the next sequencer step
	step     int     // current sequencer step (0..stepsTotal-1)

	thrusters [2]js.Value // looping hum gain nodes, one per player slot
	lastSfx   [3]float64  // rate limiters: [0] friendly shot, [1] enemy shot, [2] pickup

	rng *rand.Rand
}

// New creates the audio graph. It fails only when the platform has no Web
// Audio at all; callers may treat that as "play silently".
func New() (*Engine, error) {
	ctor := js.Global().Get("AudioContext")
	if ctor.IsUndefined() {
		ctor = js.Global().Get("webkitAudioContext")
	}
	if ctor.IsUndefined() {
		return nil, fmt.Errorf("Web Audio unavailable")
	}

	e := &Engine{ctx: ctor.New(), rng: rand.New(rand.NewSource(1))}
	e.master = e.ctx.Call("createGain")
	e.master.Call("connect", e.ctx.Get("destination"))
	e.master.Get("gain").Call("setValueAtTime", 0.9, e.ctx.Get("currentTime").Float())
	e.music = e.ctx.Call("createGain")
	e.music.Call("connect", e.master)
	e.sfx = e.ctx.Call("createGain")
	e.sfx.Call("connect", e.master)
	// Buses start silent; SetMusicVol/SetSfxVol open them.

	// Two seconds of white noise, reused by the hi-hats and thrusters.
	sr := e.ctx.Get("sampleRate").Int()
	if sr <= 0 {
		sr = 44100
	}
	buf := e.ctx.Call("createBuffer", 1, sr*2, sr)
	// js.ValueOf rejects slices, so stage the noise through a Uint8Array and
	// hand the buffer a Float32Array view over the same memory (same pattern
	// the renderer uses for vertex data).
	n := sr * 2
	jsBytes := js.Global().Get("Uint8Array").New(n * 4)
	f32 := js.Global().Get("Float32Array").New(jsBytes.Get("buffer"))
	data := make([]float32, n)
	for i := range data {
		data[i] = e.rng.Float32()*2 - 1
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(data))), n*4)
	js.CopyBytesToJS(jsBytes, b)
	buf.Call("getChannelData", 0).Call("set", f32)
	e.noise = buf

	// Thruster hums: looping noise through a bandpass, gain parked at zero.
	// The two slots get slightly different centers so P1 and P2 are
	// distinguishable when both fly.
	for i := range e.thrusters {
		src := e.ctx.Call("createBufferSource")
		src.Set("buffer", buf)
		src.Set("loop", true)
		f := e.ctx.Call("createBiquadFilter")
		f.Set("type", "bandpass")
		f.Set("frequency", 280+float64(i)*70)
		f.Set("Q", 0.9)
		g := e.ctx.Call("createGain")
		g.Get("gain").Call("setValueAtTime", 0, e.ctx.Get("currentTime").Float())
		src.Call("connect", f)
		f.Call("connect", g)
		g.Call("connect", e.sfx)
		src.Call("start")
		e.thrusters[i] = g
	}
	return e, nil
}

// Ensure resumes the context after a user gesture and enables the sequencer.
// It is safe (and cheap) to call on every keypress.
func (e *Engine) Ensure() {
	e.ready = true
	if e.ctx.Get("state").String() == "suspended" {
		e.ctx.Call("resume")
	}
}

// State reports the AudioContext state ("suspended", "running", "closed");
// the test bridge exposes it.
func (e *Engine) State() string {
	return e.ctx.Get("state").String()
}

// Tick schedules any music due within the lookahead window. Call it once per
// animation frame; it does nothing until Ensure has run and the context is
// actually running.
func (e *Engine) Tick() {
	if !e.ready {
		return
	}
	now := e.ctx.Get("currentTime").Float()
	if now <= 0 {
		return
	}
	if e.paused || e.musicVol == VolOff || e.ctx.Get("state").String() != "running" {
		e.nextNote = now + stepDur // keep the clock near the present
		return
	}
	if e.nextNote < now {
		e.nextNote = now + 0.05
	}
	for e.nextNote < now+lookahead {
		e.scheduleStep(e.step, e.nextNote)
		e.nextNote += stepDur
		e.step = (e.step + 1) % stepsTotal
	}
}

// SetMusicVol and SetSfxVol set the volume levels (game.VolChoices indices).
func (e *Engine) SetMusicVol(level int) {
	e.musicVol = level
	e.applyGains()
}

func (e *Engine) SetSfxVol(level int) {
	e.sfxVol = level
	e.applyGains()
}

// SetPaused ducks the music loop while the game is paused.
func (e *Engine) SetPaused(p bool) {
	e.paused = p
	e.applyGains()
}

func (e *Engine) applyGains() {
	now := e.ctx.Get("currentTime").Float()
	mg := musicGains[clampVol(e.musicVol)]
	if e.paused {
		mg = 0
	}
	e.music.Get("gain").Call("setTargetAtTime", mg, now, 0.05)
	e.sfx.Get("gain").Call("setTargetAtTime", sfxGains[clampVol(e.sfxVol)], now, 0.02)
}

// FriendlyShot plays the player-gun blip: a fast downward square sweep.
// Volleys collapse into one sound via a short rate limit.
func (e *Engine) FriendlyShot() {
	if !e.ready || e.sfxVol == VolOff {
		return
	}
	now := e.ctx.Get("currentTime").Float()
	if now-e.lastSfx[0] < 0.045 {
		return
	}
	e.lastSfx[0] = now
	f := 760 + e.rng.Float64()*120 // slight wobble per shot
	e.sweep(f, f*0.3, 0.09, "square", 0.22)
}

// EnemyShot plays the lower enemy-gun blip: a sawtooth growl.
func (e *Engine) EnemyShot() {
	if !e.ready || e.sfxVol == VolOff {
		return
	}
	now := e.ctx.Get("currentTime").Float()
	if now-e.lastSfx[1] < 0.045 {
		return
	}
	e.lastSfx[1] = now
	f := 300 + e.rng.Float64()*60
	e.sweep(f, f*0.35, 0.13, "sawtooth", 0.18)
}

// Pickup plays the powerup-collected jingle: a bright rising two-note blip.
// Rate-limited so a volley of drops cannot stack into a buzz.
func (e *Engine) Pickup() {
	if !e.ready || e.sfxVol == VolOff {
		return
	}
	now := e.ctx.Get("currentTime").Float()
	if now-e.lastSfx[2] < 0.08 {
		return
	}
	e.lastSfx[2] = now
	e.tone(660, now, 0.07, "square", 0.2, e.sfx)
	e.tone(990, now+0.07, 0.1, "square", 0.2, e.sfx)
}

// Thruster ramps the hum of player slot (0 or 1) while the ship moves.
func (e *Engine) Thruster(slot int, moving bool) {
	if !e.ready || slot < 0 || slot > 1 {
		return
	}
	target := 0.0
	if moving {
		target = 0.4
	}
	e.thrusters[slot].Get("gain").
		Call("setTargetAtTime", target, e.ctx.Get("currentTime").Float(), 0.05)
}

// scheduleStep voices one 16th note of the loop: bass on the beat with an
// octave hop, an eighth-note arpeggio on top, and a quiet noise hat.
func (e *Engine) scheduleStep(step int, t float64) {
	chord := chords[(step/stepsPerBar)%bars]
	inBar := step % stepsPerBar

	if inBar%4 == 0 {
		e.tone(chord[0]/2, t, 0.18, "square", 0.5, e.music)
	}
	if inBar == 14 {
		e.tone(chord[0], t, 0.09, "square", 0.35, e.music)
	}
	if inBar%2 == 0 {
		e.tone(chord[(inBar/2)%3]*4, t, 0.09, "square", 0.16, e.music)
	}
	if inBar%4 == 2 {
		e.noiseHit(t, 0.03, 0.06, e.music)
	}
}

// tone schedules one enveloped oscillator note onto dest.
func (e *Engine) tone(freq, t, dur float64, wave string, gain float64, dest js.Value) {
	os := e.ctx.Call("createOscillator")
	os.Set("type", wave)
	os.Get("frequency").Call("setValueAtTime", freq, t)
	g := e.ctx.Call("createGain")
	env := g.Get("gain")
	env.Call("setValueAtTime", 0.0001, t)
	env.Call("linearRampToValueAtTime", gain, t+0.008)
	env.Call("exponentialRampToValueAtTime", 0.0001, t+dur)
	os.Call("connect", g)
	g.Call("connect", dest)
	os.Call("start", t)
	os.Call("stop", t+dur+0.02)
}

// noiseHit schedules a short filtered noise burst (hi-hats).
func (e *Engine) noiseHit(t, dur, gain float64, dest js.Value) {
	src := e.ctx.Call("createBufferSource")
	src.Set("buffer", e.noise)
	g := e.ctx.Call("createGain")
	env := g.Get("gain")
	env.Call("setValueAtTime", gain, t)
	env.Call("exponentialRampToValueAtTime", 0.0001, t+dur)
	src.Call("connect", g)
	g.Call("connect", dest)
	src.Call("start", t)
	src.Call("stop", t+dur+0.02)
}

// sweep schedules one pitch-sweep effect note onto the sfx bus.
func (e *Engine) sweep(f0, f1, dur float64, wave string, gain float64) {
	t := e.ctx.Get("currentTime").Float()
	os := e.ctx.Call("createOscillator")
	os.Set("type", wave)
	freq := os.Get("frequency")
	freq.Call("setValueAtTime", f0, t)
	freq.Call("exponentialRampToValueAtTime", f1, t+dur)
	g := e.ctx.Call("createGain")
	env := g.Get("gain")
	env.Call("setValueAtTime", gain, t)
	env.Call("exponentialRampToValueAtTime", 0.0001, t+dur)
	os.Call("connect", g)
	g.Call("connect", e.sfx)
	os.Call("start", t)
	os.Call("stop", t+dur+0.02)
}

func clampVol(v int) int {
	if v < VolOff {
		return VolOff
	}
	if v > VolFull {
		return VolFull
	}
	return v
}
