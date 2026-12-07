package game

import "testing"

// TestSoloStartsFromMenu verifies the main-menu wiring: selecting SOLO
// starts a match immediately — no difficulty screen, since difficulty only
// describes the CPU rival — with a single human ship and no CPU brain.
func TestSoloStartsFromMenu(t *testing.T) {
	g := NewGame(7)
	g.HandleAction(ActionSelectSolo)
	if g.State != StatePlaying || g.Mode != ModeSolo {
		t.Fatalf("state = %v, mode = %v; want playing solo", g.State, g.Mode)
	}
	if len(g.Ships) != 1 {
		t.Fatalf("solo match has %d ships, want 1", len(g.Ships))
	}
	if s := g.Ships[0]; s.IsCPU || s.brain != nil {
		t.Fatal("solo ship must be a human without a CPU brain")
	}
	if len(g.Enemies) == 0 {
		t.Fatal("solo match spawned no enemies")
	}
}

// TestSoloDeterminism is the solo mirror of TestDeterminismSameSeedSameInputs:
// identical seed and input scripts must reproduce checksum for checksum, and
// a different seed must diverge.
func TestSoloDeterminism(t *testing.T) {
	const ticks = 3600
	in := scriptedInputs(55, ticks)

	run := func(seed int64) *Game {
		g := NewGame(seed)
		g.startMatch(ModeSolo)
		return g
	}
	g1, g2, g3 := run(31337), run(31337), run(31338)
	for i := 0; i < ticks; i++ {
		for _, g := range []*Game{g1, g2, g3} {
			g.Update(TickDT, in[i][0], Input{})
		}
		if i%600 == 0 {
			if g1.Checksum() != g2.Checksum() {
				t.Fatalf("checksums diverged at tick %d", i)
			}
			assertInvariants(t, g1)
		}
	}
	if g1.Checksum() != g2.Checksum() {
		t.Fatal("final checksums differ for identical seed and inputs")
	}
	if g1.Checksum() == g3.Checksum() {
		t.Fatal("different seeds produced identical solo checksums")
	}
}

// TestSoloFullMatch plays a complete solo match to its natural conclusion,
// checking invariants along the way, then verifies the game-over standings
// and that a restart keeps the mode.
func TestSoloFullMatch(t *testing.T) {
	const maxTicks = 60 * 60 * 5 // 5 simulated minutes
	g := NewGame(4242)
	g.startMatch(ModeSolo)
	r := NewRand(9)
	ticks := 0
	for ; ticks < maxTicks; ticks++ {
		in := Input{
			Left:  r.Bool(0.2),
			Right: r.Bool(0.2),
			Fire:  r.Bool(0.5),
		}
		g.Update(TickDT, in, Input{})
		if ticks%60 == 0 {
			assertInvariants(t, g)
		}
		if g.State == StateGameOver {
			break
		}
	}
	if g.State != StateGameOver {
		t.Fatalf("solo match did not terminate in %d ticks (wave %d, state %v)",
			maxTicks, g.Wave, g.State)
	}
	st := g.Standings()
	if len(st) != 1 || st[0].ID != 0 {
		t.Fatalf("solo standings = %v, want exactly the human ship", st)
	}
	if w := g.Winner(); w.ID != 0 {
		t.Fatalf("solo winner = ship %d, want the human (ship 0)", w.ID)
	}
	t.Logf("solo: game over at tick %d, wave %d | YOU %d pts/%d kills",
		ticks, g.Wave, g.Ships[0].Score, g.Ships[0].Kills)

	g.HandleAction(ActionRestart)
	if g.State != StatePlaying || g.Mode != ModeSolo || len(g.Ships) != 1 {
		t.Fatalf("restart after solo game over: state %v mode %v ships %d",
			g.State, g.Mode, len(g.Ships))
	}
}

// TestSoloBoardIgnoresStoredDifficulty pins the rule that modes without a
// difficulty knob fly the neutral board: a stale Difficulty left over from
// menu navigation must never scale the boss or the swarm in solo.
func TestSoloBoardIgnoresStoredDifficulty(t *testing.T) {
	g := NewGame(5)
	g.startMatch(ModeSolo)
	g.Difficulty = DifficultyHard // stale value from earlier menu navigation
	if th := g.bossThreat(); th != baselineThreat {
		t.Fatalf("solo boss threat = %+v, want baseline", th)
	}
	if ag := g.aggression(); ag != neutralAggression() {
		t.Fatalf("solo aggression = %+v, want neutral", ag)
	}
}
