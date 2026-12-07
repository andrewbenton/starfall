package game

import "math"

// Stage boss tuning. The stage boss is the stage finale's sole enemy: it
// holds the upper arena, drifts slowly side to side (mostly stationary),
// and fires bursts of aimed shots whose aim sweeps across the arena between
// bursts. Everything is driven by sim time and seeded at spawn, so the fight
// is fully deterministic.
const (
	stageBossY        = 150.0 // hover height
	stageBossDriftAmp = 120.0 // horizontal drift amplitude (px)
	stageBossDriftSpd = 0.5   // drift angular speed (rad/s)

	bossBurstPeriod = 2.6  // seconds between bursts
	bossBurstShots  = 4    // shots per burst
	bossBurstGap    = 0.14 // seconds between shots within a burst
	bossSweepAmp    = 0.55 // peak aim-sweep offset (radians, ~31 degrees)
	bossSweepStep   = 0.9  // radians of sweep phase advanced per burst
	bossFanSpread   = 0.09 // radians between adjacent shots of a fan
)

// stageBossHP is the stage boss's durability at the given stage number.
func stageBossHP(stage int) int { return 20 + 10*(stage-1) }

// spawnStageBoss spawns the singular stage finale: one durable boss that
// appears alone once the stage's regular waves have been cleared.
func (g *Game) spawnStageBoss() {
	stage := (g.Wave-1)/StageWaves + 1
	hp := stageBossHP(stage)
	g.formationCols = 6 // unused on boss waves; kept sane for the HUD
	g.Enemies = g.Enemies[:0]
	g.Enemies = append(g.Enemies, &Enemy{
		ID:         g.nextEnemyID,
		Type:       EnemyStageBoss,
		State:      EnemyHovering,
		Active:     true,
		X:          WorldWidth / 2,
		Y:          stageBossY,
		HP:         hp,
		MaxHP:      hp,
		burstStart: -bossBurstPeriod, // first burst fires immediately
		driftPhase: g.rng.Range(0, 2*math.Pi),
		sweepSeed:  g.rng.Range(0, 2*math.Pi),
	})
	g.nextEnemyID++
	g.diveTimer = 2.0
}

// updateStageBoss advances the stage boss: a slow drift around the arena's
// center line plus a burst-fire schedule. The boss never dives or rejoins a
// formation; it holds its hover band until destroyed.
func (g *Game) updateStageBoss(e *Enemy) {
	e.X = WorldWidth/2 + stageBossDriftAmp*math.Sin(g.Time*stageBossDriftSpd+e.driftPhase)
	e.Y = stageBossY

	// Burst schedule, fully determined by sim time: every bossBurstPeriod
	// seconds a new burst begins, and its shots leave one gap apart.
	if g.Time-e.burstStart >= bossBurstPeriod {
		e.burstStart = g.Time
		e.burstShot = 0
	}
	for e.burstShot < bossBurstShots &&
		g.Time >= e.burstStart+float64(e.burstShot)*bossBurstGap {
		g.fireBossShot(e, e.burstShot)
		e.burstShot++
	}
}

// fireBossShot launches one shot of the current burst. The aim starts at
// the nearest live ship; each burst's aim carries a sweep offset that
// ping-pongs across the arena, and the shots of a burst fan out slightly
// around it.
func (g *Game) fireBossShot(e *Enemy, shot int) {
	a := math.Pi / 2 // straight down if no ship is alive
	if t := g.nearestAliveShip(e); t != nil {
		a = math.Atan2(t.Y-e.Y, t.X-e.X)
	}
	burstIdx := int(e.burstStart / bossBurstPeriod)
	sweep := bossSweepAmp * math.Sin(float64(burstIdx)*bossSweepStep+e.sweepSeed)
	off := (float64(shot) - float64(bossBurstShots-1)/2) * bossFanSpread
	a += sweep + off
	g.spawnBullet(-1, true, e.X, e.Y+EnemyRadius,
		math.Cos(a)*EnemyBulletSpeed, math.Sin(a)*EnemyBulletSpeed)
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
