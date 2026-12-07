package game

import "math"

// PowerupType identifies a dropped powerup.
type PowerupType int

const (
	PowerMulti   PowerupType = iota // extra parallel bullet per level
	PowerSpread                     // angled side bullets per level
	PowerMissile                    // homing missile per level
	PowerSpeed                      // engine speed per level
	PowerLife                       // one extra life
)

func (t PowerupType) String() string {
	switch t {
	case PowerMulti:
		return "Multi"
	case PowerSpread:
		return "Spread"
	case PowerMissile:
		return "Missile"
	case PowerSpeed:
		return "Speed"
	case PowerLife:
		return "Life"
	}
	return "?"
}

// Tuning for drops and powerup levels. Levels stack until the ship dies (see
// hitShip); extra lives never cap.
const (
	MaxMultiLevel   = 3
	MaxSpreadLevel  = 3
	MaxMissileLevel = 2
	MaxSpeedLevel   = 3

	MultiShotGap    = 14.0 // horizontal spacing of parallel bullets
	SpreadShotAngle = 0.22 // radians per spread pair
	MissileSpeed    = 450.0
	MissileTurnRate = 5.5 // radians per second a missile can turn

	PowerupRadius    = 14.0 // pickup collision radius
	MaxedPickupScore = 200  // awarded when a maxed level is picked up

	SpeedBonusPerLevel = 0.10 // each speed level adds this fraction of ShipSpeed

	// Per-stage drop budgets: at most this many powerups drop during one
	// stage (StageWaves waves), by difficulty. The budget refreshes at every
	// stage boundary (see startWave).
	stageDropEasy   = 15
	stageDropMedium = 10
	stageDropHard   = 5

	// Drop-table cuts on rng.Float(): multi 30%, spread 25%, missile 20%,
	// speed 20%, life 5%.
	dropMultiCut   = 0.30
	dropSpreadCut  = 0.55
	dropMissileCut = 0.75
	dropSpeedCut   = 0.95
)

// Powerup is a fallen pickup drifting toward the playfield floor. SpawnT is
// the sim time the drop appeared; the CPU brain uses its age to gate how
// quickly each difficulty tier notices the pickup (see pickDrop).
type Powerup struct {
	ID     int
	Type   PowerupType
	X, Y   float64
	VX, VY float64
	SpawnT float64
	Dead   bool
}

// stageDropCap returns the per-stage powerup drop budget for a difficulty:
// the most powerups that may drop during a single stage (StageWaves waves).
func stageDropCap(d Difficulty) int {
	switch d {
	case DifficultyMedium:
		return stageDropMedium
	case DifficultyHard:
		return stageDropHard
	default:
		return stageDropEasy
	}
}

// assignWaveDrops sets this wave's drop quota and designates that many
// random enemies as carriers: shooting a carrier drops its powerup, shooting
// anyone else drops nothing. Waves therefore yield two or three drops — or
// fewer when the wave holds fewer enemies (the lone stage boss is its own
// carrier) or the stage's drop budget is spent (see stageDropCap). The flags
// are invisible to the player and drawn from g.dropRand, the stream dedicated
// to drops, so tuning the quota never reshuffles the core simulation's RNG.
func (g *Game) assignWaveDrops() {
	quota := 2 + g.dropRand.Int(2) // two or three drops per wave
	if quota > len(g.Enemies) {
		quota = len(g.Enemies)
	}
	g.waveDropQuota = quota
	// Partial Fisher-Yates: pick quota distinct enemy indices.
	idx := make([]int, len(g.Enemies))
	for i := range idx {
		idx[i] = i
	}
	for i := 0; i < quota; i++ {
		j := i + g.dropRand.Int(len(idx)-i)
		idx[i], idx[j] = idx[j], idx[i]
		g.Enemies[idx[i]].CarriesDrop = true
	}
}

// rollDropType picks which powerup a carrier drops, from the drop table.
func (g *Game) rollDropType() PowerupType {
	r := g.dropRand.Float()
	switch {
	case r < dropMultiCut:
		return PowerMulti
	case r < dropSpreadCut:
		return PowerSpread
	case r < dropMissileCut:
		return PowerMissile
	case r < dropSpeedCut:
		return PowerSpeed
	default:
		return PowerLife
	}
}

// maybeDropPowerup drops a killed carrier's powerup at the enemy's position.
// Called only for scored (bullet) kills; non-carriers drop nothing. Once the
// stage's drop budget is spent, carriers hold their drops until the next
// stage refreshes the budget.
func (g *Game) maybeDropPowerup(e *Enemy) {
	if !e.CarriesDrop {
		return
	}
	e.CarriesDrop = false
	if g.stageDropBudget <= 0 {
		return
	}
	g.stageDropBudget--
	g.spawnPowerup(e.X, e.Y, g.rollDropType())
}

func (g *Game) spawnPowerup(x, y float64, t PowerupType) {
	g.Powerups = append(g.Powerups, &Powerup{
		ID:     g.nextPowerupID,
		Type:   t,
		X:      x,
		Y:      y,
		VX:     g.dropRand.Range(-25, 25),
		VY:     g.dropRand.Range(70, 110),
		SpawnT: g.Time,
	})
	g.nextPowerupID++
}

// updatePowerups moves live powerups, culls the ones that drift off-screen,
// and collects the ones an active ship touches.
func (g *Game) updatePowerups(dt float64) {
	for _, p := range g.Powerups {
		if p.Dead {
			continue
		}
		p.X += p.VX * dt
		p.Y += p.VY * dt
		if p.Y > WorldHeight+30 || p.X < -30 || p.X > WorldWidth+30 {
			p.Dead = true
			continue
		}
		for _, s := range g.Ships {
			// Any active ship collects what it touches, the CPU rival
			// included: collection is pure physics. Whether the rival goes
			// for a drop at all is the brain's decision, gated by its
			// difficulty-scaled reaction latency (see pickDrop).
			if s.State != ShipActive {
				continue
			}
			if CirclesHit(p.X, p.Y, PowerupRadius, s.X, s.Y, ShipRadius) {
				p.Dead = true
				g.applyPowerup(s, p.Type)
				break
			}
		}
	}
	c := g.Powerups[:0]
	for _, x := range g.Powerups {
		if !x.Dead {
			c = append(c, x)
		}
	}
	g.Powerups = c
}

// applyPowerup grants the picked-up effect. Levels stack up to their maximum;
// picking one up beyond max pays score instead. Extra lives have no cap.
func (g *Game) applyPowerup(s *Ship, t PowerupType) {
	g.PowerupPickups++
	switch t {
	case PowerMulti:
		if s.MultiLevel < MaxMultiLevel {
			s.MultiLevel++
		} else {
			s.Score += MaxedPickupScore
		}
	case PowerSpread:
		if s.SpreadLevel < MaxSpreadLevel {
			s.SpreadLevel++
		} else {
			s.Score += MaxedPickupScore
		}
	case PowerMissile:
		if s.MissileLevel < MaxMissileLevel {
			s.MissileLevel++
		} else {
			s.Score += MaxedPickupScore
		}
	case PowerSpeed:
		if s.SpeedLevel < MaxSpeedLevel {
			s.SpeedLevel++
		} else {
			s.Score += MaxedPickupScore
		}
	case PowerLife:
		s.Lives++
	}
}

// steerMissile turns a homing bullet toward the nearest live enemy, at most
// MissileTurnRate per second. With no enemy in play it flies straight.
func (g *Game) steerMissile(b *Bullet, dt float64) {
	tgt := g.nearestEnemy(b.X, b.Y)
	if tgt == nil {
		return
	}
	want := math.Atan2(tgt.Y-b.Y, tgt.X-b.X)
	cur := math.Atan2(b.VY, b.VX)
	d := want - cur
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d <= -math.Pi {
		d += 2 * math.Pi
	}
	maxTurn := MissileTurnRate * dt
	if d > maxTurn {
		d = maxTurn
	} else if d < -maxTurn {
		d = -maxTurn
	}
	spd := math.Hypot(b.VX, b.VY)
	a := cur + d
	b.VX = math.Cos(a) * spd
	b.VY = math.Sin(a) * spd
}

// nearestEnemy returns the closest active, living enemy to (x, y).
func (g *Game) nearestEnemy(x, y float64) *Enemy {
	var best *Enemy
	bestD := math.MaxFloat64
	for _, e := range g.Enemies {
		if e.Dead || !e.Active {
			continue
		}
		d := math.Hypot(e.X-x, e.Y-y)
		if d < bestD {
			bestD = d
			best = e
		}
	}
	return best
}
