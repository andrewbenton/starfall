package game

import (
	"math"
	"testing"
)

// bossGame returns a two-player match advanced to the stage-finale boss
// wave, holding the singular stage boss alone.
func bossGame(t *testing.T) *Game {
	t.Helper()
	g := NewGame(7)
	g.startMatch(ModeTwoPlayer)
	for !IsBossWave(g.Wave) {
		g.startWave()
	}
	if len(g.Enemies) != 1 || g.Enemies[0].Type != EnemyStageBoss {
		t.Fatalf("boss wave should hold exactly one stage boss, got %d enemies", len(g.Enemies))
	}
	return g
}

// TestStageBossSoaksHits verifies the boss survives every player hit but
// the last and dies to it, awarding its points to the shooter; formation
// enemies still die to a single hit.
func TestStageBossSoaksHits(t *testing.T) {
	g := bossGame(t)
	boss := g.Enemies[0]
	owner := g.Ships[0]
	before := owner.Score
	for i := 1; i <= boss.MaxHP; i++ {
		g.spawnBullet(owner.ID, false, boss.X, boss.Y, 0, 0)
		g.resolveCollisions()
		wantDead := i == boss.MaxHP
		if boss.Dead != wantDead {
			t.Fatalf("hit %d/%d: boss dead = %v, want %v", i, boss.MaxHP, boss.Dead, wantDead)
		}
	}
	if got := owner.Score - before; got != EnemyStageBoss.Points() {
		t.Errorf("boss kill scored %d, want %d", got, EnemyStageBoss.Points())
	}
	if owner.Kills == 0 {
		t.Error("boss kill should count toward kills")
	}

	fg := NewGame(7)
	fg.startMatch(ModeTwoPlayer)
	e := fg.Enemies[0]
	e.Active = true // skip the entry stagger; this test is about durability
	fg.spawnBullet(0, false, e.X, e.Y, 0, 0)
	fg.resolveCollisions()
	if !e.Dead {
		t.Error("formation enemy should die to a single hit")
	}
}

// TestStageBossFiresBursts runs the boss fight with idle (but invulnerable)
// ships and checks the fire schedule: shots arrive in distinct bursts, and
// the aim sweeps across the arena from burst to burst.
func TestStageBossFiresBursts(t *testing.T) {
	g := bossGame(t)
	for _, s := range g.Ships {
		s.InvulnT = 10 // keep the fight going: no eliminations mid-test
	}
	before := g.EnemyShotsFired
	ticks := int(4.5 / TickDT) // two bursts fit; the third starts past 5s
	for i := 0; i < ticks; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	fired := g.EnemyShotsFired - before
	if fired < 6 || fired > 10 {
		t.Errorf("boss fired %d shots in 4.5s, want bursty activity around %d (two bursts of %d)",
			fired, 2*bossBurstShots, bossBurstShots)
	}

	boss := g.Enemies[0]
	if boss.Dead {
		t.Fatal("boss should still be alive after 4.5s of idle play")
	}
	// Aim sweep: each burst offsets the aim, so successive bursts must span
	// a healthy arc of the arena.
	minA, maxA := math.Inf(1), math.Inf(-1)
	for burst := 0; burst < 8; burst++ {
		boss.burstStart = float64(burst) * bossBurstPeriod
		g.Bullets = g.Bullets[:0]
		g.fireBossShot(boss, bossBurstShots/2)
		if len(g.Bullets) != 1 {
			t.Fatalf("fireBossShot spawned %d bullets, want 1", len(g.Bullets))
		}
		a := math.Atan2(g.Bullets[0].VY, g.Bullets[0].VX)
		minA = math.Min(minA, a)
		maxA = math.Max(maxA, a)
	}
	if maxA-minA < 0.5 {
		t.Errorf("boss aim sweep spans only %.2f rad across bursts, want >= 0.5", maxA-minA)
	}
}

// TestStageBossDeterminism runs two identical boss fights and requires
// identical checksums: the boss's drift, fire schedule, and sweep are all
// deterministic functions of the seed and the inputs.
func TestStageBossDeterminism(t *testing.T) {
	run := func() uint64 {
		g := NewGame(99)
		g.startMatch(ModeSingle)
		for !IsBossWave(g.Wave) {
			g.startWave()
		}
		in := Input{Right: true, Fire: true}
		for i := 0; i < 600; i++ {
			g.Update(TickDT, in, Input{})
		}
		return g.Checksum()
	}
	a, b := run(), run()
	if a != b {
		t.Errorf("identical boss fights diverged: %016x vs %016x", a, b)
	}
}
