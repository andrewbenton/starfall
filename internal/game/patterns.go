package game

import "math"

// Per-type movement patterns. All three enemy classes share the entry →
// formation → dive → return state machine, but each class moves differently
// within it, so attack waves read as distinct threats:
//
//   - Grunt:  the baseline attacker — a single steep Bezier dive aimed at a
//     ship, exiting off the bottom (the classic Galaga run).
//   - Weevil: weaves down in a serpentine, oscillating laterally around the
//     line to its target, and wiggles around its formation slot.
//   - Boss:   a strafing sweeper — a wide, shallow arc across the middle of
//     the arena that pulls back up to formation instead of exiting off the
//     bottom; the whole boss row also marches side to side in sync.

// formationOffset returns the type-specific offset applied on top of a
// formation slot. Weevils wiggle around their slot on a per-enemy phase so
// the middle rows shimmer; bosses share one phase, so the front row marches
// side to side as a single unit. Grunts hold their slot exactly.
func (g *Game) formationOffset(e *Enemy) (float64, float64) {
	switch e.Type {
	case EnemyWeevil:
		return 12 * math.Sin(g.Time*3.1+e.wigglePhase),
			5 * math.Cos(g.Time*2.3+e.wigglePhase)
	case EnemyBoss:
		return 36 * math.Sin(g.Time*0.7), 0
	}
	return 0, 0
}

// slotTarget returns the enemy's formation slot position including its
// type's formation offset. Entry, formation lock, and return flight all
// steer toward this moving target.
func (g *Game) slotTarget(e *Enemy) (float64, float64) {
	tx, ty := g.slotPos(e.Col, e.Row)
	ox, oy := g.formationOffset(e)
	return tx + ox, ty + oy
}

// launchDive arms an enemy's dive for its type. The caller has already put
// the enemy in EnemyDiving; target is the ship being attacked. Parameters
// come from the seeded RNG, so dives stay deterministic per seed.
func (g *Game) launchDive(e *Enemy, target *Ship) {
	e.diveT = 0
	e.diveDur = g.diveDuration()
	e.diveP0X, e.diveP0Y = e.X, e.Y
	e.fireT = g.rng.Range(0.2, 0.5)
	switch e.Type {
	case EnemyWeevil:
		// Serpentine: P0/P2 anchor the dive line; divePos weaves around
		// it with the amp/freq/phase drawn here.
		e.diveP2X = target.X + g.rng.Range(-60, 60)
		e.diveP2Y = WorldHeight + 80
		e.diveAmp = g.rng.Range(70, 110)
		e.diveFreq = g.rng.Range(2.0, 3.0)
		e.divePhase = g.rng.Range(0, 2*math.Pi)
	case EnemyBoss:
		// Sweeper: a wide arc toward one side band of the arena at mid
		// height. The control point sits below and just past the start so
		// the boss drops, flattens into the sweep, and pulls back up.
		if g.rng.Int(2) == 0 {
			e.diveP2X = g.rng.Range(60, 240)
		} else {
			e.diveP2X = g.rng.Range(WorldWidth-240, WorldWidth-60)
		}
		e.diveP2Y = WorldHeight*0.72 + g.rng.Range(-40, 40)
		e.diveCX = e.diveP0X + (e.diveP2X-e.diveP0X)*0.35
		e.diveCY = e.diveP0Y + 230
	default: // grunt
		e.diveP2X = target.X + g.rng.Range(-90, 90)
		e.diveP2Y = WorldHeight + 80
		e.diveCX = (e.diveP0X+e.diveP2X)/2 + g.rng.Range(-180, 180)
		e.diveCY = (e.diveP0Y + e.diveP2Y) / 2
	}
}

// divePos returns the enemy's position at dive progress t in [0,1].
func (e *Enemy) divePos(t float64) (float64, float64) {
	if e.Type == EnemyWeevil {
		// Weave around the straight P0→P2 line, tightening the amplitude
		// as the dive progresses so the end of the run stays aimed.
		bx := e.diveP0X + (e.diveP2X-e.diveP0X)*t
		by := e.diveP0Y + (e.diveP2Y-e.diveP0Y)*t
		// Subtracting sin(divePhase) anchors the weave at zero when t=0,
		// so a dive begins at the enemy's exact current position instead
		// of first teleporting sideways by up to one amplitude.
		weave := e.diveAmp * (math.Sin(2*math.Pi*e.diveFreq*t+e.divePhase) - math.Sin(e.divePhase)) * (1 - 0.55*t)
		return bx + weave, by
	}
	return bezier(e.diveP0X, e.diveP0Y, e.diveCX, e.diveCY, e.diveP2X, e.diveP2Y, t)
}
