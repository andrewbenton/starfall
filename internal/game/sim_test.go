package game

import (
	"math"
	"math/rand"
	"testing"
)

// assertInvariants verifies that the simulation stays in a sane state.
func assertInvariants(t *testing.T, g *Game) {
	t.Helper()
	finite := func(what string, f float64) {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			t.Fatalf("%s is not finite: %v", what, f)
		}
	}
	for _, s := range g.Ships {
		finite("ship.X", s.X)
		finite("ship.Y", s.Y)
		if s.State == ShipActive {
			if s.X < ShipMarginX-1 || s.X > WorldWidth-ShipMarginX+1 ||
				s.Y < ShipMinY-1 || s.Y > ShipMaxY+1 {
				t.Fatalf("active ship out of bounds: (%v, %v)", s.X, s.Y)
			}
		}
	}
	for _, b := range g.Bullets {
		finite("bullet.X", b.X)
		finite("bullet.Y", b.Y)
	}
	for _, e := range g.Enemies {
		finite("enemy.X", e.X)
		finite("enemy.Y", e.Y)
		if e.Active && (e.X < -300 || e.X > WorldWidth+300 || e.Y < -300 || e.Y > WorldHeight+300) {
			t.Fatalf("enemy far out of bounds: (%v, %v)", e.X, e.Y)
		}
	}
}

// scriptedInputs builds a deterministic pseudo-random input script.
func scriptedInputs(seed int64, ticks int) [][2]Input {
	r := rand.New(rand.NewSource(seed))
	mk := func() Input {
		return Input{
			Left:  r.Float64() < 0.15,
			Right: r.Float64() < 0.15,
			Up:    r.Float64() < 0.10,
			Down:  r.Float64() < 0.10,
			Fire:  r.Float64() < 0.35,
		}
	}
	out := make([][2]Input, ticks)
	for i := range out {
		out[i] = [2]Input{mk(), mk()}
	}
	return out
}

func TestDeterminismSameSeedSameInputs(t *testing.T) {
	const ticks = 3600
	in := scriptedInputs(99, ticks)

	g1 := NewGame(1234)
	g1.startMatch(ModeTwoPlayer, DifficultyEasy)
	g2 := NewGame(1234)
	g2.startMatch(ModeTwoPlayer, DifficultyEasy)

	for i := 0; i < ticks; i++ {
		g1.Update(TickDT, in[i][0], in[i][1])
		g2.Update(TickDT, in[i][0], in[i][1])
		if i%600 == 0 && g1.Checksum() != g2.Checksum() {
			t.Fatalf("checksums diverged at tick %d", i)
		}
		assertInvariants(t, g1)
	}
	if g1.Checksum() != g2.Checksum() {
		t.Fatal("final checksums differ for identical seed and inputs")
	}
}

func TestChecksumSensitivity(t *testing.T) {
	g1 := NewGame(1)
	g1.startMatch(ModeTwoPlayer, DifficultyEasy)
	g2 := NewGame(2)
	g2.startMatch(ModeTwoPlayer, DifficultyEasy)
	for i := 0; i < 60; i++ {
		g1.Update(TickDT, Input{}, Input{})
		g2.Update(TickDT, Input{}, Input{})
	}
	if g1.Checksum() == g2.Checksum() {
		t.Fatal("different seeds produced identical checksums")
	}
}

// TestFullMatchesAllDifficulties plays complete single-player matches to
// their natural conclusion at every difficulty, checking invariants along
// the way.
func TestFullMatchesAllDifficulties(t *testing.T) {
	const maxTicks = 60 * 60 * 5 // 5 simulated minutes
	for _, d := range []Difficulty{DifficultyEasy, DifficultyMedium, DifficultyHard} {
		g := NewGame(int64(d) + 500)
		g.startMatch(ModeSingle, d)
		r := NewRand(int64(d) + 7)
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
			t.Fatalf("difficulty %v: match did not terminate in %d ticks (wave %d, state %v)",
				d, maxTicks, g.Wave, g.State)
		}
		t.Logf("difficulty %v: game over at tick %d, wave %d | P1 %d pts/%d kills | CPU %d pts/%d kills",
			d, ticks, g.Wave,
			g.Ships[0].Score, g.Ships[0].Kills,
			g.Ships[1].Score, g.Ships[1].Kills)
	}
}

// TestFuzzStateAndActions hammers the game with random inputs and random
// menu actions across many seeds, verifying it never panics or corrupts.
func TestFuzzStateAndActions(t *testing.T) {
	r := rand.New(rand.NewSource(777))
	actions := []Action{
		ActionPause, ActionSelectSingle, ActionSelectSolo, ActionSelectTwoPlayer,
		ActionSelectEasy, ActionSelectMedium, ActionSelectHard,
		ActionRestart, ActionBackToMenu,
	}
	for seed := int64(0); seed < 5; seed++ {
		g := NewGame(seed*31 + 1)
		for i := 0; i < 20000; i++ {
			p := 0.002
			switch g.State {
			case StateMenu, StateDifficulty, StateGameOver:
				p = 0.05 // keep matches flowing
			}
			if r.Float64() < p {
				g.HandleAction(actions[r.Intn(len(actions))])
			}
			in := Input{
				Left:  r.Float64() < 0.2,
				Right: r.Float64() < 0.2,
				Up:    r.Float64() < 0.1,
				Down:  r.Float64() < 0.1,
				Fire:  r.Float64() < 0.4,
			}
			g.Update(TickDT, in, in)
			if i%500 == 0 {
				assertInvariants(t, g)
			}
			switch g.State {
			case StateMenu, StateDifficulty, StatePlaying, StateWaveClear, StatePaused, StateGameOver:
			default:
				t.Fatalf("seed %d tick %d: invalid state %v", seed, i, g.State)
			}
		}
	}
}
