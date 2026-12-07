package game

import "math"

// Stage boss tuning. Each stage finale pits the player against one durable
// boss whose fight pattern depends on the stage: four archetypes cycle in
// stage order, so stage 1 opens with the simplest pattern and later stages
// escalate. Every movement and firing schedule is a pure function of sim
// time plus the boss's seeded phases, so fights are fully deterministic.
//
// Match difficulty scales the bosses by magnitude only — durability, attack
// cadence, and bullet speed (see bossThreat). Spawn-time RNG draws are
// identical across tiers, so a given seed always produces the same fight;
// only how hard it hits changes. Boss-only scaling deliberately sidesteps
// the shelved formation-board question (aggression.go): a tougher boss hurts
// human and CPU alike and does not alter drop supply.
const (
	stageBossY        = 150.0 // hover height shared by every archetype
	stageBossDriftAmp = 120.0 // horizontal drift amplitude (px)
	stageBossDriftSpd = 0.5   // drift angular speed (rad/s)

	// Stinger (the stage-1 pattern, kept byte-for-byte in behavior): aimed
	// bursts of fan-spread shots whose aim sweeps across the arena per burst.
	bossBurstPeriod = 2.6  // seconds between bursts
	bossBurstShots  = 4    // shots per burst
	bossBurstGap    = 0.14 // seconds between shots within a burst
	bossSweepAmp    = 0.55 // peak aim-sweep offset (radians, ~31 degrees)
	bossSweepStep   = 0.9  // radians of sweep phase advanced per burst
	bossFanSpread   = 0.09 // radians between adjacent shots of a fan

	// Warden: a bobbing hover that releases full rings of evenly spaced
	// shots with exactly one slot missing. The pattern spins each ring and
	// the missing slot walks around the circle, so no safe sector lasts.
	wardenRingCount  = 12   // slots per ring; one is always skipped
	wardenRingPeriod = 3.4  // seconds between rings (pre-scaling)
	wardenRingSpin   = 2.4  // radians the pattern rotates per ring
	wardenSlotSkip   = 5    // stride of the missing-slot walk (coprime to count)
	wardenBobAmp     = 28.0 // vertical bob amplitude (px)
	wardenBobSpd     = 0.8  // bob angular speed (rad/s)

	// Lancer: a fast side-to-side sweeper that fires an aimed shot at the
	// top of each cycle, then charges deep into the ship lane and snaps
	// back, letting off a point-blank fan at the bottom of the dive.
	lancerCycle    = 3.0   // seconds per attack cycle (pre-scaling)
	lancerSweepAmp = 300.0 // horizontal sweep amplitude (px)
	lancerChargeAt = 0.18  // charge-window start, fraction of the cycle
	lancerChargeTo = 0.72  // charge-window end, fraction of the cycle
	lanceDiveY     = 620.0 // deepest point of the charge (px)

	// Prism: a slow-orbiting turret alternating phases — a rotating spiral
	// of steady shots, then wide aimed fans — so the pressure pattern keeps
	// shifting mid-fight.
	prismOrbitAmp   = 90.0 // orbit radius (px)
	prismOrbitSpd   = 0.35 // orbit angular speed (rad/s)
	prismPhaseLen   = 4.0  // seconds per phase (pre-scaling)
	prismSpiralGap  = 0.15 // seconds between spiral shots (pre-scaling)
	prismSpiralStep = 0.42 // radians the spiral arm advances per shot
	prismFanVolleys = 7    // fans per fan-phase
	prismFanLead    = 0.3  // seconds before the first fan of a phase
	prismFanGap     = 0.55 // seconds between fans (pre-scaling)
	prismFanCount   = 5    // shots per fan
	prismFanSpread  = 0.16 // radians between adjacent fan shots

	// Schedule-boundary tolerance. Event times like floor(t/period) use a
	// millionth-of-a-second epsilon so float accumulation in the tick
	// integrator never skips or duplicates a scheduled event; the window is
	// ~60,000x smaller than one tick, so it is invisible in play.
	scheduleEps = 1e-6
)

// The stage boss archetypes, cycled by stage number.
const (
	bossStinger = iota // drifting bursts with sweeping aim (the classic)
	bossWarden         // expanding rings with a rotating gap
	bossLancer         // fast sweeper that charges into the ship lane
	bossPrism          // orbiting turret: spiral phase, then fan phase
	bossVariants
)

// bossVariantFor maps a stage number to its boss archetype.
func bossVariantFor(stage int) int { return (stage - 1) % bossVariants }

// bossThreat scales a boss's durability, attack cadence, and bullet speed by
// match difficulty. Cadence multiplies every schedule period: below 1 the
// boss attacks faster. Because all schedules compare relative sim times,
// scaling periods is safe mid-flight — no stored schedule state goes stale.
type bossThreat struct {
	hpMul      float64
	cadenceMul float64
	speedMul   float64
}

// baselineThreat is the neutral tuning the boss was balanced against; it is
// also what modes without a difficulty knob (solo, two-player) use.
var baselineThreat = bossThreat{hpMul: 1, cadenceMul: 1, speedMul: 1}

func bossThreatFor(d Difficulty) bossThreat {
	switch d {
	case DifficultyEasy:
		return bossThreat{hpMul: 0.8, cadenceMul: 1.3, speedMul: 0.9}
	case DifficultyHard:
		return bossThreat{hpMul: 1.3, cadenceMul: 0.75, speedMul: 1.15}
	default: // Medium — the baseline tuning
		return baselineThreat
	}
}

// bossThreat reports the active boss scaling for this match. Difficulty
// only exists in single-player vs the CPU rival; every other mode flies the
// baseline board.
func (g *Game) bossThreat() bossThreat {
	if g.Mode != ModeSingle {
		return baselineThreat
	}
	return bossThreatFor(g.Difficulty)
}

// stageBossHP is the stage boss's base durability at the given stage number,
// before difficulty scaling.
func stageBossHP(stage int) int { return 20 + 10*(stage-1) }

// spawnStageBoss spawns the singular stage finale: one durable boss whose
// archetype cycles with the stage. It appears alone once the stage's regular
// waves have been cleared.
func (g *Game) spawnStageBoss() {
	stage := (g.Wave-1)/StageWaves + 1
	th := g.bossThreat()
	hp := int(math.Round(float64(stageBossHP(stage)) * th.hpMul))
	if hp < 2 {
		hp = 2
	}
	g.formationCols = 6 // unused on boss waves; kept sane for the HUD
	g.Enemies = g.Enemies[:0]
	g.Enemies = append(g.Enemies, &Enemy{
		ID:          g.nextEnemyID,
		Type:        EnemyStageBoss,
		State:       EnemyHovering,
		Active:      true,
		X:           WorldWidth / 2,
		Y:           stageBossY,
		HP:          hp,
		MaxHP:       hp,
		bossVariant: bossVariantFor(stage),
		// Sentinel making the stinger's first burst fire on the opening
		// tick at any cadence: one scaled period in the past.
		burstStart: -bossBurstPeriod * th.cadenceMul,
		burstShot:  -1, // "no event yet" for every variant's counter
		bossAux:    -1, // secondary event counter (lancer, prism)
		driftPhase: g.rng.Range(0, 2*math.Pi),
		sweepSeed:  g.rng.Range(0, 2*math.Pi),
	})
	g.nextEnemyID++
	g.diveTimer = 2.0
}

// updateStageBoss dispatches to the active archetype's fight pattern.
func (g *Game) updateStageBoss(e *Enemy) {
	switch e.bossVariant {
	case bossWarden:
		g.updateWarden(e)
	case bossLancer:
		g.updateLancer(e)
	case bossPrism:
		g.updatePrism(e)
	default:
		g.updateStinger(e)
	}
}

// updateStinger runs the classic pattern: a slow drift around the arena's
// center line plus a burst-fire schedule. Every burstPeriod seconds a new
// burst begins and its shots leave one gap apart, each burst's aim carrying
// a sweep offset that ping-pongs across the arena.
func (g *Game) updateStinger(e *Enemy) {
	e.X = WorldWidth/2 + stageBossDriftAmp*math.Sin(g.Time*stageBossDriftSpd+e.driftPhase)
	e.Y = stageBossY

	cad := g.bossThreat().cadenceMul
	period := bossBurstPeriod * cad
	gap := bossBurstGap * cad
	if g.Time-e.burstStart >= period {
		e.burstStart = g.Time
		e.burstShot = 0
	}
	for e.burstShot < bossBurstShots &&
		g.Time >= e.burstStart+float64(e.burstShot)*gap {
		g.fireBossShot(e, e.burstShot)
		e.burstShot++
	}
}

// updateWarden runs the ring pattern: the boss bobs gently while periodic
// rings of evenly spaced shots expand from it. Exactly one slot of each ring
// is missing; the pattern's start angle spins every ring and the gap walks
// around the circle, forcing constant repositioning.
func (g *Game) updateWarden(e *Enemy) {
	e.X = WorldWidth/2 + stageBossDriftAmp*math.Sin(g.Time*stageBossDriftSpd+e.driftPhase)
	e.Y = stageBossY + wardenBobAmp*math.Sin(g.Time*wardenBobSpd+e.sweepSeed)

	period := wardenRingPeriod * g.bossThreat().cadenceMul
	ring := int(math.Floor(g.Time/period + scheduleEps))
	if ring <= e.burstShot {
		return // this ring already went out
	}
	e.burstShot = ring
	base := e.sweepSeed + float64(ring)*wardenRingSpin
	missing := (ring * wardenSlotSkip) % wardenRingCount
	step := 2 * math.Pi / float64(wardenRingCount)
	for i := 0; i < wardenRingCount; i++ {
		if i == missing {
			continue
		}
		g.spawnBossShot(e, e.X, e.Y+EnemyRadius, base+float64(i)*step)
	}
}

// updateLancer runs the charge pattern: a triangle-wave sweep across most of
// the arena width at hover height, an aimed shot at the top of each cycle,
// then a smooth plunge toward the ship lane that bottoms out in a
// point-blank fan before the boss snaps back up. Movement stays a pure
// function of sim time; the charge only ever bends Y, never the sweep.
func (g *Game) updateLancer(e *Enemy) {
	cycle := lancerCycle * g.bossThreat().cadenceMul

	frac := e.driftPhase / (2 * math.Pi) // seeded phase offset, [0,1)
	tt := g.Time + frac*cycle
	k := int(math.Floor(tt/cycle + scheduleEps))
	u := tt - float64(k)*cycle // seconds into the current cycle

	// Sweep: one full triangle there-and-back per cycle.
	tri := math.Asin(math.Sin(2*math.Pi*u/cycle)) * 2 / math.Pi
	e.X = WorldWidth/2 + lancerSweepAmp*tri
	e.Y = stageBossY

	// Charge profile: a smooth sin^2 bulge toward the ship lane during the
	// charge window, peaking at the window's midpoint.
	q := (u/cycle - lancerChargeAt) / (lancerChargeTo - lancerChargeAt)
	if q > 0 && q < 1 {
		s := math.Sin(math.Pi * q)
		e.Y += (lanceDiveY - stageBossY) * s * s
	}

	// Aimed shot at the start of each cycle (burstShot tracks cycles).
	if k > e.burstShot {
		e.burstShot = k
		g.spawnBossShot(e, e.X, e.Y+EnemyRadius, g.aimAtShip(e))
	}
	// Point-blank fan as the charge passes its deepest point (q == 0.5);
	// bossAux makes sure it fires once per cycle.
	if q >= 0.5 && e.bossAux < k {
		e.bossAux = k
		aim := g.aimAtShip(e)
		for j := 0; j < 2; j++ {
			off := (float64(j) - 0.5) * 2 * bossFanSpread
			g.spawnBossShot(e, e.X, e.Y+EnemyRadius, aim+off)
		}
	}
}

// updatePrism runs the alternating-phase pattern: a slow orbit near the top
// center. Even phases rain a rotating spiral of steady shots; odd phases
// answer with repeated wide aimed fans. Phase membership is derived from sim
// time, so a fresh spawn picks up wherever the clock places it.
func (g *Game) updatePrism(e *Enemy) {
	th := g.bossThreat()
	e.X = WorldWidth/2 + prismOrbitAmp*math.Cos(g.Time*prismOrbitSpd+e.driftPhase)
	e.Y = stageBossY + prismOrbitAmp*0.6*math.Sin(g.Time*prismOrbitSpd+e.driftPhase)

	phaseLen := prismPhaseLen * th.cadenceMul
	frac := e.driftPhase / (2 * math.Pi)
	tt := g.Time + frac*phaseLen
	idx := int(math.Floor(tt/phaseLen + scheduleEps))
	u := tt - float64(idx)*phaseLen // seconds into the current phase

	if idx != e.bossAux { // phase changed: restart the phase-local counter
		e.bossAux = idx
		e.burstShot = 0
	}

	if idx%2 == 0 {
		// Spiral phase: one shot per gap, each rotated a fixed step further,
		// tracing a slowly turning arm of fire.
		gap := prismSpiralGap * th.cadenceMul
		n := int(math.Floor(u/gap + scheduleEps))
		limit := int(math.Floor(prismPhaseLen / prismSpiralGap)) // shots one phase can hold
		for e.burstShot <= n && e.burstShot < limit {
			g.spawnBossShot(e, e.X, e.Y+EnemyRadius,
				e.sweepSeed+float64(e.burstShot)*prismSpiralStep)
			e.burstShot++
		}
	} else {
		// Fan phase: repeated volleys of wide aimed fans.
		lead := prismFanLead * th.cadenceMul
		fgap := prismFanGap * th.cadenceMul
		m := int(math.Floor((u-lead)/fgap + scheduleEps)) // volley due index
		want := (m + 1) * prismFanCount
		if max := prismFanVolleys * prismFanCount; want > max {
			want = max
		}
		aim := g.aimAtShip(e)
		for e.burstShot < want {
			j := e.burstShot % prismFanCount
			off := (float64(j) - float64(prismFanCount-1)/2) * prismFanSpread
			g.spawnBossShot(e, e.X, e.Y+EnemyRadius, aim+off)
			e.burstShot++
		}
	}
}

// fireBossShot launches one shot of the stinger's current burst. The aim
// starts at the nearest live ship; each burst's aim carries a sweep offset
// that ping-pongs across the arena, and the shots of a burst fan out slightly
// around it.
func (g *Game) fireBossShot(e *Enemy, shot int) {
	a := g.aimAtShip(e)
	burstIdx := int(e.burstStart / bossBurstPeriod)
	sweep := bossSweepAmp * math.Sin(float64(burstIdx)*bossSweepStep+e.sweepSeed)
	off := (float64(shot) - float64(bossBurstShots-1)/2) * bossFanSpread
	g.spawnBossShot(e, e.X, e.Y+EnemyRadius, a+sweep+off)
}

// aimAtShip returns the angle from e toward the nearest ship that is
// currently flying, or straight down when no ship is alive.
func (g *Game) aimAtShip(e *Enemy) float64 {
	if t := g.nearestAliveShip(e); t != nil {
		return math.Atan2(t.Y-e.Y, t.X-e.X)
	}
	return math.Pi / 2
}

// spawnBossShot launches one enemy bullet from (ox, oy) along angle a at the
// active threat level's muzzle speed.
func (g *Game) spawnBossShot(e *Enemy, ox, oy, a float64) {
	spd := EnemyBulletSpeed * g.bossThreat().speedMul
	g.spawnBullet(-1, true, ox, oy, math.Cos(a)*spd, math.Sin(a)*spd)
}

// nearestAliveShip returns the closest ship that is currently flying.
func (g *Game) nearestAliveShip(from *Enemy) *Ship {
	var best *Ship
	bestD := math.MaxFloat64
	for _, s := range g.Ships {
		if s.State != ShipActive {
			continue
		}
		if d := dist(from.X, from.Y, s.X, s.Y); d < bestD {
			best, bestD = s, d
		}
	}
	return best
}
