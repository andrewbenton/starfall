package game

import "math"

// swayX and swayY are the formation's global oscillation offsets.
func (g *Game) swayX() float64 {
	return FormationSwayAmpX * math.Sin(g.Time*0.9)
}

func (g *Game) swayY() float64 {
	return FormationSwayAmpY * math.Sin(g.Time*1.3)
}

// slotPos returns the swaying formation slot position for a column/row.
func (g *Game) slotPos(col, row int) (float64, float64) {
	x := WorldWidth/2 + float64(col-(g.formationCols-1)/2)*FormationColGap + g.swayX()
	y := FormationTopY + float64(row)*FormationRowGap + g.swayY()
	return x, y
}

// diveInterval is the mean seconds between scheduled dives. The baseline is
// clamped first, then scaled by difficulty, so harder tiers dive more often
// even at high waves where the baseline is already at its floor.
func (g *Game) diveInterval() float64 {
	v := 2.4 - 0.15*float64(g.Wave)
	if v < 0.8 {
		v = 0.8
	}
	return v * g.aggression().diveIntervalMul
}

// diveDuration is the seconds a dive Bezier takes.
func (g *Game) diveDuration() float64 {
	v := 2.8 - 0.1*float64(g.Wave)
	if v < 1.5 {
		return 1.5
	}
	return v
}

// updateEnemies advances entry, formation sway, dives, and return flight,
// and schedules new dives on a timer.
func (g *Game) updateEnemies(dt float64) {
	g.diveTimer -= dt
	for _, e := range g.Enemies {
		if e.Dead {
			continue
		}
		if !e.Active {
			e.EntryT -= dt
			if e.EntryT <= 0 {
				e.Active = true
			} else {
				continue
			}
		}
		ox, oy := e.X, e.Y
		switch e.State {
		case EnemyEntering:
			tx, ty := g.slotTarget(e)
			e.X, e.Y = moveToward(e.X, e.Y, tx, ty, 320.0*dt)
			if dist(e.X, e.Y, tx, ty) < 6 {
				e.State = EnemyInFormation
			}
		case EnemyInFormation:
			e.X, e.Y = g.slotTarget(e)
		case EnemyDiving:
			e.diveT += dt / e.diveDur
			t := math.Min(e.diveT, 1)
			e.X, e.Y = e.divePos(t)
			e.fireT -= dt
			if e.fireT <= 0 {
				e.fireT = g.rng.Range(0.45, 0.85)
				g.fireEnemyBullet(e)
			}
			if e.diveT >= 1 {
				e.State = EnemyReturning
			}
		case EnemyReturning:
			tx, ty := g.slotTarget(e)
			e.X, e.Y = moveToward(e.X, e.Y, tx, ty, 300.0*dt)
			if dist(e.X, e.Y, tx, ty) < 8 {
				e.State = EnemyInFormation
			}
		case EnemyHovering:
			g.updateStageBoss(e)
		}
		if dt > 0 {
			e.VX = (e.X - ox) / dt
			e.VY = (e.Y - oy) / dt
		}
	}
	if g.diveTimer <= 0 {
		g.diveTimer = g.diveInterval() * g.rng.Range(0.7, 1.3)
		g.tryLaunchDive()
	}
}

// tryLaunchDive sends one random formation enemy into an attack run aimed at
// a random live ship. The run's shape depends on the enemy's type (see
// patterns.go).
func (g *Game) tryLaunchDive() {
	var candidates []*Enemy
	for _, e := range g.Enemies {
		if !e.Dead && e.Active && e.State == EnemyInFormation {
			candidates = append(candidates, e)
		}
	}
	if len(candidates) == 0 {
		return
	}
	target := g.randomAliveShip()
	if target == nil {
		return
	}
	e := candidates[g.rng.Int(len(candidates))]
	e.State = EnemyDiving
	g.launchDive(e, target)
}

// randomAliveShip picks a random ship that is currently flying.
func (g *Game) randomAliveShip() *Ship {
	var alive []*Ship
	for _, s := range g.Ships {
		if s.State == ShipActive {
			alive = append(alive, s)
		}
	}
	if len(alive) == 0 {
		return nil
	}
	return alive[g.rng.Int(len(alive))]
}

// fireEnemyBullet launches an aimed (spread-jittered) enemy shot.
func (g *Game) fireEnemyBullet(e *Enemy) {
	dx, dy := 0.0, 1.0 // straight down by default
	if t := g.randomAliveShip(); t != nil {
		vx, vy := t.X-e.X, t.Y-e.Y
		if vy > 20 {
			m := math.Hypot(vx, vy)
			dx, dy = vx/m, vy/m
		}
	}
	a := math.Atan2(dy, dx) + g.rng.Range(-0.12, 0.12)
	g.spawnBullet(-1, true, e.X, e.Y+EnemyRadius, math.Cos(a)*EnemyBulletSpeed, math.Sin(a)*EnemyBulletSpeed)
}
