package game

import (
	"testing"
)

// cpuMatchResult records one single-player match for difficulty comparison.
type cpuMatchResult struct {
	kills      int // enemies the CPU destroyed
	hitsTaken  int // CPU lives lost over the match
	eliminated bool
	survival   float64 // seconds survived; the full duration if never eliminated
	humanKills int     // sanity: the scripted human was contributing too
}

// runCPUMatch runs a single-player match against a scripted human pilot.
//
// The human ship is made effectively immortal (a measurement scaffold, not
// a gameplay change) so every match runs the full duration and CPU
// performance can be compared across difficulties under identical
// conditions: same waves, same dive pressure, same scripted human.
//
// The scripted human holds fire and sweeps left/right on a fixed cadence —
// a deliberately mediocre player, identical at every difficulty.
// stripWaveDrops clears the wave's powerup carriers. The measurement
// scaffold compares CPU skill under identical conditions; drop luck (which
// enemies carry drops, where they land, who collects them) is not CPU skill,
// so the harness disables drops entirely. Now that the rival courts drops
// too, stripping them is also what keeps drop-pursuit speed — a difficulty
// knob — from leaking into the tier comparison. Clearing after every Update
// is enough: startWave designates the next wave's carriers inside an Update
// that returns before any collision resolution, so no kill can ever spend a
// carrier before the strip runs.
func stripWaveDrops(g *Game) {
	for _, e := range g.Enemies {
		e.CarriesDrop = false
	}
	g.waveDropQuota = 0
}

func runCPUMatch(t *testing.T, d Difficulty, seed int64, duration float64) cpuMatchResult {
	t.Helper()
	g := newTestMatch(ModeSingle, d, seed)
	human := g.Ships[0]
	human.Lives = 1 << 30
	cpu := g.Ships[1]
	stripWaveDrops(g) // wave 1's carriers are designated before the loop

	survival := duration
	eliminated := false
	ticks := int(duration / TickDT)
	for i := 0; i < ticks; i++ {
		if g.State != StatePlaying && g.State != StateWaveClear {
			break
		}
		in := Input{Fire: true}
		sweepLeft := int(g.Time/1.3)%2 == 0
		in.Left = sweepLeft
		in.Right = !sweepLeft
		g.Update(TickDT, in, Input{})
		stripWaveDrops(g)
		if !eliminated && cpu.State == ShipEliminated {
			eliminated = true
			survival = g.Time
		}
	}

	hits := ShipStartLives - cpu.Lives
	if hits < 0 {
		hits = 0
	}
	return cpuMatchResult{
		kills:      cpu.Kills,
		hitsTaken:  hits,
		eliminated: eliminated,
		survival:   survival,
		humanKills: human.Kills,
	}
}

// TestCPUMatchDifficultyOrdering is the match-level counterpart to the
// isolated CPU tests: it plays full single-player matches (dives live, a
// scripted human rival present) and verifies the difficulty tiers actually
// differ in what players experience — harder CPUs destroy more enemies and
// survive longer.
//
// Survival is time-to-elimination (censored at the match duration). Hits
// taken was the first candidate metric but it saturates: bullet-rain
// attrition plus post-hit invulnerability means every tier eats its three
// lives regardless of skill, so the difference between tiers only shows up
// in HOW FAST each one dies.
//
// This test exists because isolated scenario tests showed tier ordering
// while real matches did not: parameters that cancel each other out
// (eager firing compensating for sloppy aim, identical fire rates,
// unskilled ram avoidance) were invisible until measured head-to-head.
func TestCPUMatchDifficultyOrdering(t *testing.T) {
	const (
		seeds    = 12
		duration = 90.0
	)
	type agg struct{ kills, hits, elim, survival, human float64 }
	var res [3]agg
	diffs := []Difficulty{DifficultyEasy, DifficultyMedium, DifficultyHard}
	names := []string{"easy", "medium", "hard"}

	for di, d := range diffs {
		for s := 0; s < seeds; s++ {
			r := runCPUMatch(t, d, int64(s*7919+di*104729), duration)
			res[di].kills += float64(r.kills)
			res[di].hits += float64(r.hitsTaken)
			res[di].survival += r.survival
			if r.eliminated {
				res[di].elim++
			}
			res[di].human += float64(r.humanKills)
		}
	}

	t.Logf("over %.0fs x %d seeds per difficulty:", duration, seeds)
	for di, n := range names {
		a := &res[di]
		t.Logf("  %-6s cpuKills=%6.1f survival=%5.1fs cpuHits=%5.2f eliminated=%4.1f/%d humanKills=%6.1f",
			n, a.kills/seeds, a.survival/seeds, a.hits/seeds, a.elim/float64(seeds), seeds, a.human/seeds)
	}

	for di := 1; di < 3; di++ {
		if !(res[di].kills > res[di-1].kills) {
			t.Fatalf("expected %s CPU to out-kill %s CPU over full matches, got %v vs %v",
				names[di], names[di-1], res[di], res[di-1])
		}
		if !(res[di].survival > res[di-1].survival) {
			t.Fatalf("expected %s CPU to survive longer than %s CPU over full matches, got %v vs %v",
				names[di], names[di-1], res[di], res[di-1])
		}
	}
}
