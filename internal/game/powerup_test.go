package game

import (
	"math"
	"testing"
)

// powerupTestGame returns a two-player match with dive scheduling disabled:
// no enemy dives, so no enemy fire interferes with the powerup mechanics
// under test (same isolation trick the CPU tests use).
func powerupTestGame(t *testing.T) *Game {
	t.Helper()
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 11)
	g.diveTimer = 1e9
	return g
}

// TestRollDropTypeDistribution checks the drop table: every powerup type
// appears at roughly its table share, and the extra life is the rarest.
func TestRollDropTypeDistribution(t *testing.T) {
	g := NewGame(42)
	const trials = 20000
	counts := map[PowerupType]int{}
	for i := 0; i < trials; i++ {
		counts[g.rollDropType()]++
	}
	// Table shares: multi 30%, spread 25%, missile 20%, speed 20%, life 5%.
	want := map[PowerupType]float64{
		PowerMulti: 0.30, PowerSpread: 0.25, PowerMissile: 0.20,
		PowerSpeed: 0.20, PowerLife: 0.05,
	}
	for ty, share := range want {
		got := float64(counts[ty]) / trials
		// sigma <= 0.0036 at p=0.30 over 20000 trials; ±0.04 is >10 sigma.
		if got < share-0.04 || got > share+0.04 {
			t.Errorf("%v share = %.4f, want ~%.2f", ty, got, share)
		}
	}
	if counts[PowerLife] >= counts[PowerMissile] || counts[PowerLife] >= counts[PowerSpeed] {
		t.Errorf("extra life should be the rarest: life=%d missile=%d speed=%d",
			counts[PowerLife], counts[PowerMissile], counts[PowerSpeed])
	}
}

// TestWaveDropQuota verifies the per-wave drop quota: a wave designates
// exactly two or three random enemies as carriers, and killing every enemy
// drops exactly that many powerups — carriers drop, nobody else does.
func TestWaveDropQuota(t *testing.T) {
	g := powerupTestGame(t)
	quota := g.waveDropQuota
	if quota < 2 || quota > 3 {
		t.Fatalf("wave drop quota = %d, want 2 or 3", quota)
	}
	carriers := 0
	for _, e := range g.Enemies {
		if e.CarriesDrop {
			carriers++
		}
	}
	if carriers != quota {
		t.Errorf("designated %d carriers, want %d", carriers, quota)
	}

	// Kill the whole wave: each carrier must drop exactly once, and no
	// non-carrier may drop. Snapshot first — resolveCollisions compacts
	// g.Enemies in place. Mark victims active: collisions skip enemies
	// whose staggered entry has not elapsed, and this test never ticks.
	victims := append([]*Enemy(nil), g.Enemies...)
	for _, e := range victims {
		e.Active = true
		g.spawnBullet(0, false, e.X, e.Y, 0, 0)
		g.resolveCollisions()
	}
	if len(g.Powerups) != quota {
		t.Errorf("killing the whole wave dropped %d powerups, want %d",
			len(g.Powerups), quota)
	}
}

// TestStageDropBudget verifies the per-stage drop cap: every difficulty
// starts a stage with its own budget (15 easy, 10 medium, 5 hard), carriers
// hold their drops once the budget is spent, and the budget refreshes when
// the next stage begins.
func TestStageDropBudget(t *testing.T) {
	want := map[Difficulty]int{
		DifficultyEasy:   15,
		DifficultyMedium: 10,
		DifficultyHard:   5,
	}
	for _, diff := range []Difficulty{DifficultyEasy, DifficultyMedium, DifficultyHard} {
		g := newTestMatch(ModeTwoPlayer, diff, 11)
		g.diveTimer = 1e9
		if g.stageDropBudget != want[diff] {
			t.Fatalf("%v: stage drop budget = %d, want %d", diff, g.stageDropBudget, want[diff])
		}

		// Spend the budget down to its very last drop, then verify the
		// wave's remaining carriers hold theirs.
		g.stageDropBudget = 1
		killWaveCarriers(g)
		if len(g.Powerups) != 1 || g.stageDropBudget != 0 {
			t.Fatalf("%v: last-drop wave dropped %d powerups (budget left %d), want 1 (budget 0)",
				diff, len(g.Powerups), g.stageDropBudget)
		}
		killWaveCarriers(g) // wave 1 has no carriers left
		if len(g.Powerups) != 1 {
			t.Errorf("%v: carriers dropped past the budget: %d powerups live, want 1",
				diff, len(g.Powerups))
		}

		// The budget refreshes when the next stage begins (wave 6).
		for g.Wave <= StageWaves {
			g.startWave()
		}
		if g.stageDropBudget != want[diff] {
			t.Errorf("%v: budget = %d at the start of stage 2, want %d",
				diff, g.stageDropBudget, want[diff])
		}
	}
}

// killWaveCarriers kills every designated carrier of the current wave with
// point-blank player bullets, the same trick TestWaveDropQuota uses.
func killWaveCarriers(g *Game) {
	victims := append([]*Enemy(nil), g.Enemies...)
	for _, e := range victims {
		if e.CarriesDrop {
			e.Active = true
			g.spawnBullet(0, false, e.X, e.Y, 0, 0)
			g.resolveCollisions()
		}
	}
}

// TestBossKillDropsPowerup verifies the stage boss always drops exactly one
// powerup when killed by player fire.
func TestBossKillDropsPowerup(t *testing.T) {
	g := bossGame(t)
	boss := g.Enemies[0]
	owner := g.Ships[0]
	for i := 1; i <= boss.MaxHP; i++ {
		g.spawnBullet(owner.ID, false, boss.X, boss.Y, 0, 0)
		g.resolveCollisions()
	}
	if !boss.Dead {
		t.Fatal("boss should be dead")
	}
	if len(g.Powerups) != 1 {
		t.Fatalf("stage boss kill dropped %d powerups, want exactly 1", len(g.Powerups))
	}
}

// TestPowerupCollectionAndLevels drops each powerup type just above the
// player ship and verifies it is collected and applied.
func TestPowerupCollectionAndLevels(t *testing.T) {
	for _, ty := range []PowerupType{PowerMulti, PowerSpread, PowerMissile, PowerSpeed, PowerLife} {
		g := powerupTestGame(t)
		s := g.Ships[0]
		lives0 := s.Lives
		g.Powerups = []*Powerup{{ID: 0, Type: ty, X: s.X, Y: s.Y - 40, VY: 90}}

		collected := false
		for i := 0; i < 60; i++ {
			g.Update(TickDT, Input{}, Input{})
			if len(g.Powerups) == 0 {
				collected = true
				break
			}
		}
		if !collected {
			t.Fatalf("%v: powerup was not collected within 60 ticks", ty)
		}
		if g.PowerupPickups != 1 {
			t.Errorf("%v: PowerupPickups = %d, want 1", ty, g.PowerupPickups)
		}
		switch ty {
		case PowerMulti:
			if s.MultiLevel != 1 {
				t.Errorf("multi level = %d, want 1", s.MultiLevel)
			}
		case PowerSpread:
			if s.SpreadLevel != 1 {
				t.Errorf("spread level = %d, want 1", s.SpreadLevel)
			}
		case PowerMissile:
			if s.MissileLevel != 1 {
				t.Errorf("missile level = %d, want 1", s.MissileLevel)
			}
		case PowerSpeed:
			if s.SpeedLevel != 1 {
				t.Errorf("speed level = %d, want 1", s.SpeedLevel)
			}
		case PowerLife:
			if s.Lives != lives0+1 {
				t.Errorf("lives = %d, want %d", s.Lives, lives0+1)
			}
		}
	}
}

// TestPowerupMaxLevelGivesScore verifies that picking up a weapon powerup
// beyond its maximum level pays score instead of stacking.
func TestPowerupMaxLevelGivesScore(t *testing.T) {
	for _, ty := range []PowerupType{PowerMulti, PowerSpread, PowerMissile, PowerSpeed} {
		g := powerupTestGame(t)
		s := g.Ships[0]
		switch ty {
		case PowerMulti:
			s.MultiLevel = MaxMultiLevel
		case PowerSpread:
			s.SpreadLevel = MaxSpreadLevel
		case PowerMissile:
			s.MissileLevel = MaxMissileLevel
		case PowerSpeed:
			s.SpeedLevel = MaxSpeedLevel
		}
		score0 := s.Score
		g.Powerups = []*Powerup{{ID: 0, Type: ty, X: s.X, Y: s.Y}}

		for i := 0; i < 10 && len(g.Powerups) > 0; i++ {
			g.Update(TickDT, Input{}, Input{})
		}
		if len(g.Powerups) != 0 {
			t.Fatalf("%v: powerup was not collected", ty)
		}
		if got := s.Score - score0; got != MaxedPickupScore {
			t.Errorf("%v: maxed pickup scored %d, want %d", ty, got, MaxedPickupScore)
		}
		switch ty {
		case PowerMulti:
			if s.MultiLevel != MaxMultiLevel {
				t.Errorf("multi level stacked past max: %d", s.MultiLevel)
			}
		case PowerSpread:
			if s.SpreadLevel != MaxSpreadLevel {
				t.Errorf("spread level stacked past max: %d", s.SpreadLevel)
			}
		case PowerMissile:
			if s.MissileLevel != MaxMissileLevel {
				t.Errorf("missile level stacked past max: %d", s.MissileLevel)
			}
		case PowerSpeed:
			if s.SpeedLevel != MaxSpeedLevel {
				t.Errorf("speed level stacked past max: %d", s.SpeedLevel)
			}
		}
	}
}

// TestFirePatternWithPowerups fires one volley with every weapon level up
// and checks the resulting formation: parallel multi bullets, angled spread
// pairs, and one homing missile per missile level.
func TestFirePatternWithPowerups(t *testing.T) {
	g := powerupTestGame(t)
	s := g.Ships[0]
	s.MultiLevel, s.SpreadLevel, s.MissileLevel = 2, 1, 1
	s.Cooldown = 0
	g.fireShip(s)

	// 3 parallel + 2 spread + 1 missile.
	if len(g.Bullets) != 6 {
		t.Fatalf("volley spawned %d bullets, want 6", len(g.Bullets))
	}
	homing, parallel, spread := 0, 0, 0
	for _, b := range g.Bullets {
		spd := math.Hypot(b.VX, b.VY)
		switch {
		case b.Homing:
			homing++
			if math.Abs(spd-MissileSpeed) > 1e-9 {
				t.Errorf("missile speed = %.2f, want %.0f", spd, MissileSpeed)
			}
		case math.Abs(b.VX) < 1e-9 && b.VY < 0:
			parallel++
			if math.Abs(spd-BulletSpeed) > 1e-9 {
				t.Errorf("parallel bullet speed = %.2f, want %.0f", spd, BulletSpeed)
			}
		default:
			spread++
			if math.Abs(spd-BulletSpeed) > 1e-9 {
				t.Errorf("spread bullet speed = %.2f, want %.0f", spd, BulletSpeed)
			}
			// Angle from straight up must be exactly one spread step.
			a := math.Abs(math.Atan2(b.VX, -b.VY))
			if math.Abs(a-SpreadShotAngle) > 1e-9 {
				t.Errorf("spread bullet angle = %.4f, want %.4f", a, SpreadShotAngle)
			}
		}
	}
	if homing != 1 || parallel != 3 || spread != 2 {
		t.Errorf("volley composition: homing=%d parallel=%d spread=%d, want 1/3/2",
			homing, parallel, spread)
	}
}

// TestMissileHomesOnEnemy verifies a missile curves toward a stationary
// enemy and kills it. It drives updateBullets/resolveCollisions directly —
// a full Update would fly the hand-placed enemy back to its formation slot.
func TestMissileHomesOnEnemy(t *testing.T) {
	g := powerupTestGame(t)
	s := g.Ships[0]
	s.MissileLevel = 1
	s.Cooldown = 0
	g.Enemies = []*Enemy{{
		ID: 100, Type: EnemyGrunt, State: EnemyInFormation,
		Active: true, X: 600, Y: 300, HP: 1, MaxHP: 1,
	}}
	e := g.Enemies[0] // keep the pointer: compact() drops dead enemies
	g.fireShip(s)
	var m *Bullet // the volley is the base shot plus the missile
	for _, b := range g.Bullets {
		if b.Homing {
			m = b
		}
	}
	if m == nil {
		t.Fatal("no homing missile spawned")
	}

	aligned := false
	killed := false
	for i := 0; i < 600 && !killed; i++ {
		g.updateBullets(TickDT)
		g.resolveCollisions()
		if e.Dead {
			killed = true
			break
		}
		if m.Dead {
			break // missile expired without a kill
		}
		spd := math.Hypot(m.VX, m.VY)
		if math.Abs(spd-MissileSpeed) > 1e-6 {
			t.Fatalf("tick %d: missile speed drifted to %.3f, want %.0f", i, spd, MissileSpeed)
		}
		if i >= 5 {
			want := math.Atan2(e.Y-m.Y, e.X-m.X)
			d := math.Abs(wrapAngle(want - math.Atan2(m.VY, m.VX)))
			if d < 0.15 {
				aligned = true
			}
		}
	}
	if !aligned {
		t.Error("missile never turned toward the enemy (turn rate too low?)")
	}
	if !killed {
		t.Error("missile never killed the enemy it was homing on")
	}
}

// wrapAngle normalizes an angle to (-pi, pi].
func wrapAngle(a float64) float64 {
	for a > math.Pi {
		a -= 2 * math.Pi
	}
	for a <= -math.Pi {
		a += 2 * math.Pi
	}
	return a
}

// TestPowerupLevelsLostOnDeath verifies weapon levels reset when the ship
// is hit: they stack until death.
func TestPowerupLevelsLostOnDeath(t *testing.T) {
	g := powerupTestGame(t)
	s := g.Ships[0]
	s.MultiLevel, s.SpreadLevel, s.MissileLevel, s.SpeedLevel = 2, 1, 1, 1
	s.InvulnT = 0
	g.spawnBullet(-1, true, s.X, s.Y-60, 0, EnemyBulletSpeed)

	hit := false
	for i := 0; i < 60; i++ {
		g.Update(TickDT, Input{}, Input{})
		if s.State != ShipActive {
			hit = true
			break
		}
	}
	if !hit {
		t.Fatal("enemy bullet never hit the ship")
	}
	if s.Lives != ShipStartLives-1 {
		t.Errorf("lives = %d, want %d", s.Lives, ShipStartLives-1)
	}
	if s.MultiLevel != 0 || s.SpreadLevel != 0 || s.MissileLevel != 0 || s.SpeedLevel != 0 {
		t.Errorf("levels survived the hit: M=%d S=%d H=%d T=%d, want all 0",
			s.MultiLevel, s.SpreadLevel, s.MissileLevel, s.SpeedLevel)
	}
}

// TestSpeedPowerupIncreasesShipSpeed verifies the speed powerup: each level
// adds SpeedBonusPerLevel of the base ship speed, applied identically on
// both axes (the movement code shares one speed for x and y).
func TestSpeedPowerupIncreasesShipSpeed(t *testing.T) {
	g := powerupTestGame(t)
	s := g.Ships[0]
	x0 := s.X

	// Baseline glide: one tick of full-right input.
	g.Update(TickDT, Input{Right: true}, Input{})
	dxBase := s.X - x0
	if dxBase <= 0 {
		t.Fatal("ship did not move right")
	}

	// The same tick at max speed level travels exactly 1 + bonus*max farther.
	s.X = x0
	s.SpeedLevel = MaxSpeedLevel
	g.Update(TickDT, Input{Right: true}, Input{})
	dxMax := s.X - x0

	want := dxBase * (1 + SpeedBonusPerLevel*MaxSpeedLevel)
	if math.Abs(dxMax-want) > 1e-9 {
		t.Errorf("max-speed glide = %.9f, want %.9f (ratio %.4f)",
			dxMax, want, dxMax/dxBase)
	}

	// And the speed helper agrees at every level.
	for lvl := 0; lvl <= MaxSpeedLevel; lvl++ {
		s.SpeedLevel = lvl
		wantSpd := ShipSpeed * (1 + SpeedBonusPerLevel*float64(lvl))
		if got := shipSpeedFor(s); math.Abs(got-wantSpd) > 1e-12 {
			t.Errorf("shipSpeedFor(level %d) = %.6f, want %.6f", lvl, got, wantSpd)
		}
	}
}

// TestBulletCapGrowsWithPowerups checks the in-flight bullet cap formula.
func TestBulletCapGrowsWithPowerups(t *testing.T) {
	g := powerupTestGame(t)
	s := g.Ships[0]
	if got := g.maxBullets(s); got != ShipMaxBullets {
		t.Errorf("base cap = %d, want %d", got, ShipMaxBullets)
	}
	s.MultiLevel, s.SpreadLevel, s.MissileLevel = 3, 3, 2
	want := ShipMaxBullets + MaxMultiLevel + 2*MaxSpreadLevel + 2*MaxMissileLevel
	if got := g.maxBullets(s); got != want {
		t.Errorf("maxed cap = %d, want %d", got, want)
	}
}

// TestPowerupFallsOffscreen verifies powerups drift down and are culled
// once they leave the playfield.
func TestPowerupFallsOffscreen(t *testing.T) {
	g := powerupTestGame(t)
	// x=100 is well clear of both ships (280 / 520), so nothing collects it.
	g.Powerups = []*Powerup{{ID: 0, Type: PowerMulti, X: 100, Y: WorldHeight - 20, VY: 90}}
	for i := 0; i < 60 && len(g.Powerups) > 0; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	if len(g.Powerups) != 0 {
		t.Errorf("powerup survived off-screen culling: %+v", g.Powerups[0])
	}
}
