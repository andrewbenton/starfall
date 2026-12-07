package game

import "math"

// cpuConfig holds the heuristic skill parameters for one difficulty tier.
// The CPU is a pure state-machine pilot: it perceives threats and targets
// from the public game state and emits an Input. No learning, no LLM.
type cpuConfig struct {
	ReactionTime      float64 // seconds a threat must loom before it is reacted to
	AimErrorDeg       float64 // peak aim jitter applied to CPU shots (degrees)
	LeadFactor        float64 // how much moving targets are lead-predicted (0..1)
	FireTolerance     float64 // max |dx| (world units) that counts as aligned
	FireCooldown      float64 // tier-specific minimum seconds between CPU shots
	Aggression        float64 // probability gate applied to each fire opportunity
	DodgeSkill        float64 // probability a looming bullet triggers a dodge
	DodgeEnemySkill   float64 // probability a dive-vigilance roll succeeds
	DiveCheckInterval float64 // seconds between dive-vigilance rolls
	HoverY            float64 // preferred patrol altitude
	DropReactionTime  float64 // seconds a drop must fall before the CPU goes for it
}

// cpuConfigFor returns the heuristic profile for a difficulty tier.
func cpuConfigFor(d Difficulty) cpuConfig {
	switch d {
	case DifficultyEasy:
		// Deliberately weak across the board — a beatable rival: slow to
		// react, sloppy aim, poor lead, a hesitant trigger, the worst
		// evasion of the three tiers, and the slowest to notice a dropped
		// powerup.
		return cpuConfig{
			ReactionTime: 0.65, AimErrorDeg: 13.0, LeadFactor: 0.15,
			FireTolerance: 50, FireCooldown: 0.75, Aggression: 0.35,
			DodgeSkill: 0.25, DodgeEnemySkill: 0.10, DiveCheckInterval: 0.50,
			HoverY: WorldHeight * 0.78, DropReactionTime: 2.5,
		}
	case DifficultyMedium:
		return cpuConfig{
			ReactionTime: 0.28, AimErrorDeg: 5.5, LeadFactor: 0.60,
			FireTolerance: 28, FireCooldown: 0.34, Aggression: 0.70,
			DodgeSkill: 0.55, DodgeEnemySkill: 0.45, DiveCheckInterval: 0.25,
			HoverY: WorldHeight * 0.74, DropReactionTime: 1.2,
		}
	case DifficultyHard:
		return cpuConfig{
			ReactionTime: 0.12, AimErrorDeg: 2.0, LeadFactor: 0.95,
			FireTolerance: 16, FireCooldown: ShipFireCooldown, Aggression: 0.92,
			DodgeSkill: 0.95, DodgeEnemySkill: 0.85, DiveCheckInterval: 0.15,
			HoverY: WorldHeight * 0.70, DropReactionTime: 0.4,
		}
	}
	return cpuConfigFor(DifficultyMedium)
}

// cpuBrain is the per-ship heuristic pilot state.
type cpuBrain struct {
	cfg cpuConfig
	rng *Rand

	threatID        int // ID of the bullet currently being tracked
	threatSeenT     float64
	threatRolledID  int     // threat whose dodge decision has been made (one per threat)
	diveCheckT      float64 // countdown to the next dive-vigilance roll
	dodgeFromBullet bool    // whether the active dodge is bullet-sourced (locks fire)
	fireT           float64 // tier fire-rate timer: seconds until the next shot
	dodgeDir        float64 // -1 left, +1 right
	dodgeT          float64 // remaining dodge time
}

func newCPUBrain(cfg cpuConfig, rg *Rand) *cpuBrain {
	return &cpuBrain{cfg: cfg, rng: rg, threatID: -1}
}

// Think produces this tick's Input for the CPU ship. It is deterministic:
// all randomness comes from the brain's own Rand.
func (b *cpuBrain) Think(g *Game, s *Ship, dt float64) Input {
	var in Input
	if s.State != ShipActive {
		return in
	}
	b.fireT -= dt

	// --- Threat perception and evasion -------------------------------
	threat, threatTTI := g.findThreat(s)
	if threat == nil {
		b.threatID = -1
		b.threatSeenT = 0
		b.threatRolledID = -1
	} else if threat.ID != b.threatID {
		b.threatID = threat.ID
		b.threatSeenT = 0
	} else {
		b.threatSeenT += dt
	}

	dodging := false
	if b.dodgeT > 0 {
		b.dodgeT -= dt
		dodging = true
	}
	if threat != nil && !dodging && b.threatSeenT >= b.cfg.ReactionTime && b.threatRolledID != threat.ID {
		// One decision per threat, win or lose: a pilot commits (or fails
		// to commit) once, not every tick.
		b.threatRolledID = threat.ID
		if b.rng.Bool(b.cfg.DodgeSkill) {
			if threat.X < s.X {
				b.dodgeDir = 1
			} else if threat.X > s.X {
				b.dodgeDir = -1
			} else {
				if b.rng.Range(0, 1) < 0.5 {
					b.dodgeDir = -1
				} else {
					b.dodgeDir = 1
				}
			}
			b.dodgeT = math.Min(threatTTI+0.15, 1.0)
			b.dodgeFromBullet = true
			s.Dodges++
			dodging = true
		}
	}

	// --- Dive evasion: skill-gated ram avoidance ------------------------
	// Dodging bullets is only half of survival: divers kill by ramming, and
	// the close-range flee reflex further down is ungated and identical for
	// every tier. While a diver looms the pilot re-rolls its nerve on a
	// tier-specific cadence: easy freezes up, hard barely blinks. A failed
	// roll is not fatal — the next vigilance tick gets another chance — so
	// the tier gap compounds over a whole dive run instead of resting on a
	// single early coin flip.
	if !dodging {
		if dv := b.findDiveThreat(g, s); dv != nil {
			b.diveCheckT -= dt
			if b.diveCheckT <= 0 {
				b.diveCheckT = b.cfg.DiveCheckInterval
				if b.rng.Bool(b.cfg.DodgeEnemySkill) {
					if dv.X < s.X {
						b.dodgeDir = 1
					} else if dv.X > s.X {
						b.dodgeDir = -1
					} else {
						if b.rng.Range(0, 1) < 0.5 {
							b.dodgeDir = -1
						} else {
							b.dodgeDir = 1
						}
					}
					b.dodgeT = 0.40
					b.dodgeFromBullet = false
					s.Dodges++
					dodging = true
				}
			}
		} else {
			b.diveCheckT = 0
		}
	}

	// --- Target selection with lead prediction ------------------------
	target := b.pickTarget(g, s)
	var aimX float64
	hasTarget := false
	if target != nil {
		hasTarget = true
		ttf := dist(s.X, s.Y, target.X, target.Y) / BulletSpeed
		aimX = target.X + target.VX*b.cfg.LeadFactor*ttf
	}

	// --- Horizontal intent --------------------------------------------
	// Priority: evasive maneuvers and the close-range flee reflex outrank
	// everything else; an opportunistic powerup run outranks lining up on
	// the shooting target, because drops fall off-screen in seconds while
	// targets wait. Survival always wins over a dropped pickup.
	fleeX, fleeY, fleeing := b.fleeVector(g, s)
	moveX := 0.0
	switch {
	case dodging:
		moveX = b.dodgeDir
	case hasTarget:
		dx := aimX - s.X
		switch {
		case dx > 6:
			moveX = 1
		case dx < -6:
			moveX = -1
		}
	}
	if !dodging && !fleeing {
		if p := b.pickDrop(g, s); p != nil {
			dx := p.X - s.X
			switch {
			case dx > 6:
				moveX = 1
			case dx < -6:
				moveX = -1
			}
		}
	}

	// --- Vertical intent: hover, but flee close enemies ---------------
	moveY := 0.0
	if fleeing {
		moveX += fleeX
		moveY = fleeY
	} else {
		if s.Y > b.cfg.HoverY+8 {
			moveY = -1
		} else if s.Y < b.cfg.HoverY-8 {
			moveY = 1
		}
	}

	in.Left = moveX < -0.5
	in.Right = moveX > 0.5
	in.Up = moveY < -0.5
	in.Down = moveY > 0.5

	// --- Fire decision --------------------------------------------------
	// A bullet dodge is a committed evasive dive — the pilot cannot shoot
	// while tucked. A dive dodge is a jink; the gun stays hot.
	fireLock := dodging && b.dodgeFromBullet
	if hasTarget && !fireLock && target.Y < s.Y-20 &&
		math.Abs(aimX-s.X) < b.cfg.FireTolerance &&
		b.fireT <= 0 && s.Cooldown <= 0 && g.bulletsFor(s.ID) < g.maxBullets(s) &&
		b.rng.Bool(b.cfg.Aggression) {
		in.Fire = true
		b.fireT = b.cfg.FireCooldown
		// Triangular aim jitter, scaled: easy sprays ~±16°, hard ~±3°.
		s.AimOffset = b.rng.TriJitter() * b.cfg.AimErrorDeg * 1.5 * math.Pi / 180
	} else {
		s.AimOffset = 0
	}
	return in
}

// findThreat returns the most urgent descending enemy bullet near the ship
// and its time-to-impact in seconds. It returns (nil, 0) when unthreatened.
func (g *Game) findThreat(s *Ship) (*Bullet, float64) {
	var best *Bullet
	bestTTI := math.MaxFloat64
	for _, b := range g.Bullets {
		if !b.FromEnemy || b.Dead || b.VY <= 0 {
			continue
		}
		if math.Abs(b.X-s.X) > 40 {
			continue
		}
		tti := (s.Y - b.Y) / b.VY
		if tti <= 0 || tti > 1.6 {
			continue
		}
		if tti < bestTTI {
			bestTTI = tti
			best = b
		}
	}
	if best == nil {
		return nil, 0
	}
	return best, bestTTI
}

// findDiveThreat returns the most urgent diving enemy: the closest one
// actively swooping down toward the ship. Only committed dive runs count —
// formation and returning enemies are not imminent rams.
func (b *cpuBrain) findDiveThreat(g *Game, s *Ship) *Enemy {
	var best *Enemy
	bestD := math.MaxFloat64
	for _, e := range g.Enemies {
		if e.Dead || !e.Active || e.State != EnemyDiving {
			continue
		}
		if e.VY <= 20 { // not descending toward the ship band
			continue
		}
		d := dist(s.X, s.Y, e.X, e.Y)
		if d > 170 || d >= bestD {
			continue
		}
		bestD = d
		best = e
	}
	return best
}

// pickTarget chooses the enemy the CPU currently wants to shoot: the
// closest active enemy above the patrol line.
func (b *cpuBrain) pickTarget(g *Game, s *Ship) *Enemy {
	var best *Enemy
	bestD := math.MaxFloat64
	for _, e := range g.Enemies {
		if e.Dead || !e.Active || e.Y >= s.Y-40 {
			continue
		}
		d := math.Abs(e.X-s.X) + math.Abs(e.Y-s.Y)*0.5
		if d < bestD {
			bestD = d
			best = e
		}
	}
	return best
}

// pickDrop returns the powerup the CPU is currently courting: the live drop
// closest in X that has been on the field long enough for this tier's
// reaction latency. Younger drops are invisible to the pilot — easy tiers
// sit on pickups for seconds while hard tiers snatch them almost
// immediately. The caller gates this on survival: a dodging or fleeing
// pilot never courts a drop.
func (b *cpuBrain) pickDrop(g *Game, s *Ship) *Powerup {
	var best *Powerup
	bestDx := math.MaxFloat64
	for _, p := range g.Powerups {
		if p.Dead {
			continue
		}
		if g.Time-p.SpawnT < b.cfg.DropReactionTime {
			continue
		}
		if dx := math.Abs(p.X - s.X); dx < bestDx {
			bestDx = dx
			best = p
		}
	}
	return best
}

// fleeVector returns a normalized-away input when an enemy is too close.
func (b *cpuBrain) fleeVector(g *Game, s *Ship) (float64, float64, bool) {
	for _, e := range g.Enemies {
		if e.Dead || !e.Active {
			continue
		}
		if dist(s.X, s.Y, e.X, e.Y) < 120 {
			fx := 0.0
			if e.X > s.X {
				fx = -1
			} else if e.X < s.X {
				fx = 1
			}
			fy := 0.0
			if e.Y > s.Y {
				fy = -1 // enemy below: retreat upward
			} else if e.Y < s.Y {
				fy = 1
			}
			return fx, fy, true
		}
	}
	return 0, 0, false
}
