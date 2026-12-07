package game

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"sort"
)

// State is the top-level game state.
type State int

const (
	StateMenu State = iota
	StateDifficulty
	StatePlaying
	StateWaveClear
	StatePaused
	StateGameOver
	StateOptions
)

func (s State) String() string {
	switch s {
	case StateMenu:
		return "Menu"
	case StateDifficulty:
		return "Difficulty"
	case StatePlaying:
		return "Playing"
	case StateWaveClear:
		return "WaveClear"
	case StatePaused:
		return "Paused"
	case StateGameOver:
		return "GameOver"
	case StateOptions:
		return "Options"
	}
	return "?"
}

// Game is the complete, engine-free simulation. It has no rendering or
// platform dependencies: the browser layer feeds it Inputs and reads its
// exported state.
type Game struct {
	Mode       Mode
	Difficulty Difficulty
	State      State
	Options    Options // presentation settings; inert to the simulation
	Time       float64 // simulated seconds in the current match
	Wave       int

	// Cumulative shot counters since the Game was created. The web layer
	// edge-detects them to play sound effects on the frame a shot leaves a
	// ship. They never reset between matches and are not part of Checksum.
	PlayerShotsFired int
	EnemyShotsFired  int

	// PowerupPickups counts collected powerups since the Game was created,
	// for the same edge-detect sound purpose. Not part of Checksum.
	PowerupPickups int

	Ships    []*Ship
	Bullets  []*Bullet
	Enemies  []*Enemy
	Powerups []*Powerup

	seed          int64
	rng           *Rand
	dropRand      *Rand // dedicated powerup-drop stream; keeps drop tuning from reshuffling the core sim stream
	nextBulletID  int
	nextEnemyID   int
	nextPowerupID int

	formationCols   int
	diveTimer       float64
	waveClearT      float64
	waveDropQuota   int   // powerup carriers still to drop this wave (powerup.go)
	stageDropBudget int   // powerups still allowed to drop this stage; refreshes at stage boundaries (powerup.go)
	optCursor       int   // options-screen row selector
	optsBack        State // where the options screen returns to (menu or pause)
}

// NewGame returns a game sitting at the title menu. The seed makes the
// whole simulation reproducible.
func NewGame(seed int64) *Game {
	return &Game{State: StateMenu, Options: DefaultOptions(), seed: seed,
		rng: NewRand(seed), dropRand: NewRand(seed ^ 0x9E37)}
}

// Reseed changes the seed used by the next match.
func (g *Game) Reseed(seed int64) { g.seed = seed }

// OptCursor returns the options-screen row currently selected.
func (g *Game) OptCursor() int { return g.optCursor }

// MusicDucked reports whether the soundtrack should stay silent: while the
// game is paused, or while the options screen is open from a pause (the
// match is still on hold behind it).
func (g *Game) MusicDucked() bool {
	return g.State == StatePaused ||
		(g.State == StateOptions && g.optsBack == StatePaused)
}

// HandleAction applies a discrete user command (see Action).
func (g *Game) HandleAction(a Action) {
	switch g.State {
	case StateMenu:
		switch a {
		case ActionSelectSingle:
			g.State = StateDifficulty
		case ActionSelectSolo:
			g.startMatch(ModeSolo)
		case ActionSelectTwoPlayer:
			g.startMatch(ModeTwoPlayer)
		case ActionOptions:
			g.optCursor = 0
			g.optsBack = StateMenu
			g.State = StateOptions
		}
	case StateDifficulty:
		switch a {
		case ActionSelectEasy:
			g.startMatch(ModeSingle, DifficultyEasy)
		case ActionSelectMedium:
			g.startMatch(ModeSingle, DifficultyMedium)
		case ActionSelectHard:
			g.startMatch(ModeSingle, DifficultyHard)
		case ActionBackToMenu:
			g.State = StateMenu
		}
	case StateOptions:
		switch a {
		case ActionOptPrev:
			g.optCursor = (g.optCursor + NumOptions - 1) % NumOptions
		case ActionOptNext:
			g.optCursor = (g.optCursor + 1) % NumOptions
		case ActionOptDec:
			g.Options.Adjust(g.optCursor, -1)
		case ActionOptInc:
			g.Options.Adjust(g.optCursor, +1)
		case ActionBackToMenu:
			// Options can be opened from the main menu or from the pause
			// menu; going back returns to whichever screen opened it.
			g.State = g.optsBack
			g.optsBack = StateMenu
		}
	case StatePlaying:
		if a == ActionPause {
			g.State = StatePaused
		}
	case StatePaused:
		switch a {
		case ActionPause:
			g.State = StatePlaying
		case ActionOptions:
			g.optCursor = 0
			g.optsBack = StatePaused
			g.State = StateOptions
		case ActionBackToMenu:
			// Quitting the match: abandon it and return to the main menu.
			g.State = StateMenu
		}
	case StateGameOver:
		switch a {
		case ActionRestart:
			g.startMatch(g.Mode, g.Difficulty)
		case ActionBackToMenu:
			g.State = StateMenu
		}
	}
}

// startMatch begins a fresh match. Difficulty is optional and only used by
// single-player mode.
func (g *Game) startMatch(mode Mode, diff ...Difficulty) {
	g.Mode = mode
	if len(diff) > 0 {
		g.Difficulty = diff[0]
	}
	g.rng = NewRand(g.seed)
	g.dropRand = NewRand(g.seed ^ 0x9E37)
	g.Time = 0
	g.Wave = 0
	g.Bullets = nil
	g.Enemies = nil
	g.Powerups = nil
	g.nextBulletID = 0
	g.nextEnemyID = 0
	g.nextPowerupID = 0
	g.State = StatePlaying

	mk := func(id int, isCPU bool) *Ship {
		return &Ship{
			ID:      id,
			IsCPU:   isCPU,
			X:       respawnX(id),
			Y:       WorldHeight - 70,
			Lives:   ShipStartLives,
			State:   ShipActive,
			InvulnT: InvulnDuration,
		}
	}
	p1 := mk(0, false)
	switch mode {
	case ModeTwoPlayer:
		g.Ships = []*Ship{p1, mk(1, false)}
	case ModeSolo:
		g.Ships = []*Ship{p1}
	default:
		p2 := mk(1, true)
		p2.brain = newCPUBrain(cpuConfigFor(g.Difficulty), NewRand(g.seed^0x5EED))
		g.Ships = []*Ship{p1, p2}
	}

	g.startWave()
}

func respawnX(id int) float64 {
	if id == 0 {
		return WorldWidth * 0.35
	}
	return WorldWidth * 0.65
}

// Update advances the simulation by dt seconds. in1 drives ship 0; in2
// drives ship 1 and is ignored where ship 1 is absent (solo) or CPU-driven
// (single-player vs the rival, steered by its heuristic brain).
func (g *Game) Update(dt float64, in1, in2 Input) {
	switch g.State {
	case StateWaveClear:
		g.waveClearT -= dt
		if g.waveClearT <= 0 {
			g.startWave()
			g.State = StatePlaying
		}
		return
	case StatePlaying:
	default:
		return // menu, difficulty, options, paused, game over: frozen
	}

	g.Time += dt

	if len(g.Ships) > 1 {
		if s := g.Ships[1]; s.IsCPU && s.State == ShipActive {
			in2 = s.brain.Think(g, s, dt)
		}
	}

	g.updateShips(dt, in1, in2)
	g.updateBullets(dt)
	g.updateEnemies(dt)
	g.resolveCollisions()
	g.updatePowerups(dt)
	g.updateRespawns(dt)

	if len(g.Enemies) == 0 {
		g.State = StateWaveClear
		g.waveClearT = WaveClearDuration
		return
	}
	humansAlive := false
	for _, s := range g.Ships {
		if !s.IsCPU && s.State != ShipEliminated {
			humansAlive = true
		}
	}
	if !humansAlive {
		g.State = StateGameOver
	}
}

func (g *Game) updateShips(dt float64, in1, in2 Input) {
	inputs := [2]Input{in1, in2}
	for _, s := range g.Ships {
		s.Cooldown -= dt
		if s.InvulnT > 0 {
			s.InvulnT -= dt
		}
		if s.State != ShipActive {
			continue
		}
		in := inputs[s.ID]
		mx, my := 0.0, 0.0
		if in.Left {
			mx -= 1
		}
		if in.Right {
			mx += 1
		}
		if in.Up {
			my -= 1
		}
		if in.Down {
			my += 1
		}
		if mx != 0 && my != 0 { // normalize diagonals
			mx *= 0.7071067811865475
			my *= 0.7071067811865475
		}
		spd := shipSpeedFor(s)
		s.X = clamp(s.X+mx*spd*dt, ShipMarginX, WorldWidth-ShipMarginX)
		s.Y = clamp(s.Y+my*spd*dt, ShipMinY, ShipMaxY)

		if in.Fire && s.Cooldown <= 0 && g.bulletsFor(s.ID) < g.maxBullets(s) {
			g.fireShip(s)
		}
	}
}

// fireShip launches one volley: the base shot, parallel bullets for each
// multi level, angled pairs for each spread level, and homing missiles for
// each missile level.
func (g *Game) fireShip(s *Ship) {
	s.Cooldown = ShipFireCooldown
	if s.IsCPU {
		g.EnemyShotsFired++ // the rival's guns read as enemy fire
	} else {
		g.PlayerShotsFired++
	}
	off := s.AimOffset
	ox, oy := math.Sin(off), -math.Cos(off)

	// Base shot plus (MultiLevel) parallel copies, spaced MultiShotGap apart
	// along the axis perpendicular to the aim.
	n := s.MultiLevel + 1
	px, py := -oy, ox // unit vector perpendicular to the aim direction
	for i := 0; i < n; i++ {
		d := float64(i-(n-1)/2) * MultiShotGap
		g.spawnBullet(s.ID, false, s.X+d*px, s.Y-ShipRadius+d*py,
			ox*BulletSpeed, oy*BulletSpeed)
	}

	// Spread: one angled bullet per side per level.
	for k := 1; k <= s.SpreadLevel; k++ {
		for _, sign := range []float64{1, -1} {
			a := off + sign*float64(k)*SpreadShotAngle
			g.spawnBullet(s.ID, false, s.X, s.Y-ShipRadius,
				math.Sin(a)*BulletSpeed, -math.Cos(a)*BulletSpeed)
		}
	}

	// Missiles: slower, homing, launched from slightly offset muzzles so
	// identical levels separate into distinct trajectories.
	for i := 0; i < s.MissileLevel; i++ {
		dx := float64(i-(s.MissileLevel-1)/2) * 16
		a := off + float64(i-(s.MissileLevel-1)/2)*0.3
		b := g.spawnBullet(s.ID, false, s.X+dx, s.Y-ShipRadius,
			math.Sin(a)*MissileSpeed, -math.Cos(a)*MissileSpeed)
		b.Homing = true
	}
}

// maxBullets is the number of live bullets a ship may keep in flight: the
// base cap plus one per multi level, two per spread level, two per missile
// level.
func (g *Game) maxBullets(s *Ship) int {
	return ShipMaxBullets + s.MultiLevel + 2*s.SpreadLevel + 2*s.MissileLevel
}

// shipSpeedFor is the ship's movement speed: the base speed plus
// SpeedBonusPerLevel per speed powerup level.
func shipSpeedFor(s *Ship) float64 {
	return ShipSpeed * (1 + SpeedBonusPerLevel*float64(s.SpeedLevel))
}

func (g *Game) bulletsFor(id int) int {
	n := 0
	for _, b := range g.Bullets {
		if b.Owner == id && !b.Dead {
			n++
		}
	}
	return n
}

func (g *Game) spawnBullet(owner int, fromEnemy bool, x, y, vx, vy float64) *Bullet {
	if fromEnemy {
		g.EnemyShotsFired++
	}
	b := &Bullet{
		ID: g.nextBulletID, Owner: owner, FromEnemy: fromEnemy,
		X: x, Y: y, VX: vx, VY: vy,
	}
	g.Bullets = append(g.Bullets, b)
	g.nextBulletID++
	return b
}

func (g *Game) updateBullets(dt float64) {
	for _, b := range g.Bullets {
		if b.Homing && !b.Dead {
			g.steerMissile(b, dt)
		}
		b.X += b.VX * dt
		b.Y += b.VY * dt
		if b.Y < -20 || b.Y > WorldHeight+20 || b.X < -20 || b.X > WorldWidth+20 {
			b.Dead = true
		}
	}
	g.compact()
}

func (g *Game) updateRespawns(dt float64) {
	for _, s := range g.Ships {
		if s.State != ShipWaitingRespawn {
			continue
		}
		s.RespawnT -= dt
		if s.RespawnT <= 0 {
			s.State = ShipActive
			s.InvulnT = InvulnDuration
			s.X = respawnX(s.ID)
			s.Y = WorldHeight - 70
			s.Cooldown = 0
		}
	}
}

// Standings returns ships in final order: the ship that outlived the field
// leads. A ship that is still alive outranks an eliminated one; among
// eliminated ships the one that ran out of lives last wins; exact ties fall
// back to score, then kills, then ID.
func (g *Game) Standings() []*Ship {
	out := append([]*Ship(nil), g.Ships...)
	sort.SliceStable(out, func(i, j int) bool {
		return rankBetter(out[i], out[j])
	})
	return out
}

// Winner returns the top of the standings — the ship that ran out of lives
// last, or was the only one left standing. Meaningful at StateGameOver,
// when the match is decided.
func (g *Game) Winner() *Ship {
	st := g.Standings()
	if len(st) == 0 {
		return nil
	}
	return st[0]
}

// rankBetter reports whether ship a belongs above ship b in the final
// standings. Survival comes first — an eliminated ship never outranks one
// still flying — then how long each ship outlived the other (ElimT), and
// only then the old score-based tiebreakers. This is what keeps a pilot
// who runs out of lives first from "winning" on points alone.
func rankBetter(a, b *Ship) bool {
	aOut, bOut := a.State == ShipEliminated, b.State == ShipEliminated
	if aOut != bOut {
		return !aOut
	}
	if aOut && a.ElimT != b.ElimT {
		return a.ElimT > b.ElimT
	}
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	if a.Kills != b.Kills {
		return a.Kills > b.Kills
	}
	return a.ID < b.ID
}

// Checksum returns a deterministic hash of the full simulation state. It
// exists for tests that verify reproducibility; it is not used at runtime.
func (g *Game) Checksum() uint64 {
	h := fnv.New64a()
	var buf [8]byte
	wf := func(f float64) {
		binary.LittleEndian.PutUint64(buf[:], math.Float64bits(math.Round(f*1000)))
		h.Write(buf[:])
	}
	wi := func(v int) {
		binary.LittleEndian.PutUint64(buf[:], uint64(v))
		h.Write(buf[:])
	}
	wi(int(g.State))
	wi(int(g.Mode))
	wi(int(g.Difficulty))
	wi(g.Wave)
	wf(g.Time)
	for _, s := range g.Ships {
		wi(s.ID)
		wi(s.Lives)
		wi(int(s.State))
		wi(s.Score)
		wi(s.Kills)
		wf(s.X)
		wf(s.Y)
		wf(s.Cooldown)
		wf(s.RespawnT)
		wf(s.InvulnT)
		wf(s.ElimT)
		wf(s.AimOffset)
		wi(s.MultiLevel)
		wi(s.SpreadLevel)
		wi(s.MissileLevel)
		wi(s.SpeedLevel)
	}
	for _, b := range g.Bullets {
		wi(b.ID)
		wi(b.Owner)
		wf(b.X)
		wf(b.Y)
		wf(b.VX)
		wf(b.VY)
	}
	for _, p := range g.Powerups {
		wi(p.ID)
		wi(int(p.Type))
		wf(p.X)
		wf(p.Y)
		wf(p.VX)
		wf(p.VY)
		wf(p.SpawnT)
	}
	for _, e := range g.Enemies {
		wi(e.ID)
		wi(int(e.Type))
		wi(int(e.State))
		wi(int(e.EntryT * 1000))
		wf(e.X)
		wf(e.Y)
		wf(e.diveT)
		wf(e.fireT)
	}
	return h.Sum64()
}
