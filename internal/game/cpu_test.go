package game

import (
	"testing"
)

func TestCPUConfigOrdering(t *testing.T) {
	e, m, h := cpuConfigFor(DifficultyEasy), cpuConfigFor(DifficultyMedium), cpuConfigFor(DifficultyHard)
	less := func(a, b float64) bool { return a < b }
	greater := func(a, b float64) bool { return a > b }

	if !(less(h.ReactionTime, m.ReactionTime) && less(m.ReactionTime, e.ReactionTime)) {
		t.Error("reaction time must improve easy -> medium -> hard")
	}
	if !(less(h.AimErrorDeg, m.AimErrorDeg) && less(m.AimErrorDeg, e.AimErrorDeg)) {
		t.Error("aim error must shrink easy -> medium -> hard")
	}
	if !(less(h.FireTolerance, m.FireTolerance) && less(m.FireTolerance, e.FireTolerance)) {
		t.Error("fire tolerance must tighten easy -> medium -> hard")
	}
	if !(greater(h.Aggression, m.Aggression) && greater(m.Aggression, e.Aggression)) {
		t.Error("aggression must rise easy -> medium -> hard")
	}
	if !(greater(h.DodgeSkill, m.DodgeSkill) && greater(m.DodgeSkill, e.DodgeSkill)) {
		t.Error("dodge skill must rise easy -> medium -> hard")
	}
	if !(greater(h.LeadFactor, m.LeadFactor) && greater(m.LeadFactor, e.LeadFactor)) {
		t.Error("lead factor must rise easy -> medium -> hard")
	}
	if !(less(h.FireCooldown, m.FireCooldown) && less(m.FireCooldown, e.FireCooldown)) {
		t.Error("fire cooldown must shrink easy -> medium -> hard")
	}
	if !(greater(h.DodgeEnemySkill, m.DodgeEnemySkill) && greater(m.DodgeEnemySkill, e.DodgeEnemySkill)) {
		t.Error("dive-evasion skill must rise easy -> medium -> hard")
	}
	if !(less(h.DiveCheckInterval, m.DiveCheckInterval) && less(m.DiveCheckInterval, e.DiveCheckInterval)) {
		t.Error("dive-vigilance interval must shrink easy -> medium -> hard")
	}
	if !(less(h.DropReactionTime, m.DropReactionTime) && less(m.DropReactionTime, e.DropReactionTime)) {
		t.Error("drop reaction latency must shrink easy -> medium -> hard")
	}
}

// TestCPUAimAccuracyOrdering runs full single-player matches and verifies
// that the harder the difficulty, the more enemies the CPU rival destroys
// over the same wall of simulated time.
func TestCPUAimAccuracyOrdering(t *testing.T) {
	const seeds = 8
	kills := map[Difficulty]int{}
	for _, d := range []Difficulty{DifficultyEasy, DifficultyMedium, DifficultyHard} {
		total := 0
		for seed := 1; seed <= seeds; seed++ {
			g := newTestMatch(ModeSingle, d, int64(seed*100))
			g.diveTimer = 1e9 // isolate aiming skill from dive chaos
			for i := 0; i < 60*20; i++ {
				g.Update(TickDT, Input{}, Input{})
				if g.State != StatePlaying {
					break
				}
			}
			total += g.Ships[1].Kills
		}
		kills[d] = total
	}
	t.Logf("CPU kills over %ds x %d seeds: easy=%d medium=%d hard=%d", 20, seeds,
		kills[DifficultyEasy], kills[DifficultyMedium], kills[DifficultyHard])
	if !(kills[DifficultyHard] > kills[DifficultyMedium] && kills[DifficultyMedium] > kills[DifficultyEasy]) {
		t.Fatalf("expected hard > medium > easy kills, got %v", kills)
	}
}

// TestCPUDodgeOrdering isolates the evasion heuristic: with no valid
// targets (an inert placeholder enemy keeps the wave from clearing), the
// CPU hovers in place while aimed fire rains on it. Harder difficulties
// must commit to more successful dodges and take fewer hits.
func TestCPUDodgeOrdering(t *testing.T) {
	const seeds = 8
	const maxLives = 100000
	type result struct{ dodges, hits int }
	res := map[Difficulty]result{}
	for _, d := range []Difficulty{DifficultyEasy, DifficultyMedium, DifficultyHard} {
		total := result{}
		for seed := 1; seed <= seeds; seed++ {
			g := newTestMatch(ModeSingle, d, int64(seed*13))
			g.diveTimer = 1e9
			// Replace the formation with a single inert enemy: it never
			// activates, is never targetable, and never collides — it just
			// keeps len(Enemies) > 0 so the wave-clear freeze never stalls
			// the rain of bullets. With no real targets the CPU only hovers
			// and dodges, isolating the evasion heuristic.
			g.Enemies = []*Enemy{{
				ID: 9999, Type: EnemyGrunt, State: EnemyEntering,
				Active: false, EntryT: 1e9, X: 40, Y: 860,
			}}
			cpu := g.Ships[1]
			cpu.Lives = maxLives
			r := NewRand(int64(seed))
			for tick := 0; tick < 60*24; tick++ {
				// One aimed shot every 1.2s: flight time is ~0.9s, so only
				// one bullet is ever in play and each threat resolves alone.
				if tick%72 == 0 {
					g.spawnBullet(-1, true, cpu.X+r.Range(-15, 15), cpu.Y-220, 0, EnemyBulletSpeed)
				}
				g.Update(TickDT, Input{}, Input{})
			}
			total.dodges += cpu.Dodges
			total.hits += maxLives - cpu.Lives
		}
		res[d] = total
	}
	t.Logf("CPU over 24s x %d seeds: easy %+v | medium %+v | hard %+v", seeds,
		res[DifficultyEasy], res[DifficultyMedium], res[DifficultyHard])
	if !(res[DifficultyHard].dodges > res[DifficultyMedium].dodges &&
		res[DifficultyMedium].dodges > res[DifficultyEasy].dodges) {
		t.Fatalf("expected hard > medium > easy dodges, got %v", res)
	}
	// Hit counts are compressed by post-hit respawn invulnerability, so only
	// the endpoints are asserted; the dodge ordering above is the sharp signal.
	if !(res[DifficultyHard].hits < res[DifficultyEasy].hits) {
		t.Fatalf("expected hard to take fewer hits than easy, got %v", res)
	}
}

func TestCPUFightsAndStaysInBounds(t *testing.T) {
	g := newTestMatch(ModeSingle, DifficultyHard, 21)
	for i := 0; i < 60*30; i++ {
		g.Update(TickDT, Input{}, Input{})
		s := g.Ships[1]
		if s.X < ShipMarginX-1e-6 || s.X > WorldWidth-ShipMarginX+1e-6 {
			t.Fatalf("CPU out of horizontal bounds at tick %d: x=%v", i, s.X)
		}
		if s.Y < ShipMinY-1e-6 || s.Y > ShipMaxY+1e-6 {
			t.Fatalf("CPU out of vertical bounds at tick %d: y=%v", i, s.Y)
		}
		if g.State == StateGameOver {
			break
		}
	}
	if g.Ships[1].Kills == 0 {
		t.Fatal("hard CPU scored no kills in 30s — AI is not functioning")
	}
}

func TestCPUEliminatedStopsActing(t *testing.T) {
	g := newTestMatch(ModeSingle, DifficultyEasy, 33)
	g.diveTimer = 1e9
	cpu := g.Ships[1]
	cpu.State = ShipEliminated
	scoreBefore, killsBefore := cpu.Score, cpu.Kills
	bulletsBefore := g.nextBulletID
	for i := 0; i < 300; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	if cpu.Score != scoreBefore || cpu.Kills != killsBefore {
		t.Fatal("eliminated CPU is still scoring")
	}
	_ = bulletsBefore
}

// inertWave replaces the formation with a single placeholder that never
// activates, never fires, and never collides — it just keeps
// len(Enemies) > 0 so the wave-clear freeze never stalls the loop. The
// drop-pursuit tests use it to isolate pickup behavior from combat.
func inertWave(g *Game) {
	g.Enemies = []*Enemy{{
		ID: 9999, Type: EnemyGrunt, State: EnemyEntering,
		Active: false, EntryT: 1e9, X: 40, Y: 860,
	}}
}

// TestCPUDropPursuitLatency verifies the difficulty-scaled drop reaction:
// a drop that just appeared is invisible to every tier, and once the
// tier's reaction time has elapsed the CPU steers toward the drop it is
// courting.
func TestCPUDropPursuitLatency(t *testing.T) {
	for _, d := range []Difficulty{DifficultyEasy, DifficultyMedium, DifficultyHard} {
		cfg := cpuConfigFor(d)
		g := newTestMatch(ModeSingle, d, 7)
		g.diveTimer = 1e9
		inertWave(g)
		cpu := g.Ships[1]

		// A drop that just appeared: the pilot has not noticed it yet, so
		// it emits no horizontal intent toward it.
		drop := &Powerup{ID: 0, Type: PowerMulti, X: cpu.X + 120, Y: 400, VY: 90, SpawnT: g.Time}
		g.Powerups = []*Powerup{drop}
		in := cpu.brain.Think(g, cpu, TickDT)
		if in.Left || in.Right {
			t.Errorf("%v: CPU steered toward a drop younger than its %.2fs latency", d, cfg.DropReactionTime)
		}

		// The same drop past the latency: the CPU commits to getting it.
		drop.SpawnT = g.Time - cfg.DropReactionTime - 0.01
		in = cpu.brain.Think(g, cpu, TickDT)
		if !in.Right || in.Left {
			t.Errorf("%v: CPU did not steer right toward a matured drop at x=%v (ship x=%v)",
				d, drop.X, cpu.X)
		}
	}
}

// TestCPUDropPursuitYieldsToDodge verifies survival outranks a dropped
// pickup: a pilot committed to an evasive dodge ignores a matured drop on
// the far side.
func TestCPUDropPursuitYieldsToDodge(t *testing.T) {
	g := newTestMatch(ModeSingle, DifficultyHard, 5)
	g.diveTimer = 1e9
	inertWave(g)
	cpu := g.Ships[1]
	b := cpu.brain
	b.dodgeT = 0.5 // mid-dodge, jinking left
	b.dodgeDir = -1
	g.Powerups = []*Powerup{{ID: 0, Type: PowerMulti, X: cpu.X + 120, Y: 400, VY: 90, SpawnT: g.Time - 10}}

	in := b.Think(g, cpu, TickDT)
	if !in.Left || in.Right {
		t.Fatal("dodge must override drop pursuit")
	}
}

// TestCPUCollectsPowerup plays a pickup through the full simulation: the
// drop falls past the CPU's patrol band and the rival steers under it and
// collects it. Dives are off and the formation is inert, so nothing else
// can interfere.
func TestCPUCollectsPowerup(t *testing.T) {
	g := newTestMatch(ModeSingle, DifficultyHard, 17)
	g.diveTimer = 1e9
	inertWave(g)
	cpu := g.Ships[1]
	// Right of the CPU's spawn point and well above its hover band: the
	// pilot aligns horizontally, holds station, and the drop falls through.
	g.Powerups = []*Powerup{{ID: 0, Type: PowerMulti, X: cpu.X + 100, Y: 200, VY: 90, SpawnT: g.Time}}

	collected := false
	for i := 0; i < 60*8 && !collected; i++ {
		g.Update(TickDT, Input{}, Input{})
		collected = len(g.Powerups) == 0
	}
	if !collected {
		t.Fatal("CPU never collected the drop in 8s")
	}
	if cpu.MultiLevel != 1 {
		t.Errorf("cpu multi level = %d, want 1", cpu.MultiLevel)
	}
	if g.PowerupPickups != 1 {
		t.Errorf("PowerupPickups = %d, want 1", g.PowerupPickups)
	}
}
