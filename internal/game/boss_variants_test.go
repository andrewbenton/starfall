package game

import (
	"math"
	"testing"
)

// advanceToBossForStage runs the match forward until it sits on the given
// stage's finale wave (stage 1 is wave 5, stage 2 wave 10, ...) and returns
// with the boss alone on the field. Safe to call repeatedly on the same
// match as long as the target stage does not regress.
func advanceToBossForStage(t *testing.T, g *Game, stage int) {
	t.Helper()
	guard := 0
	for !(IsBossWave(g.Wave) && Stage(g.Wave) == stage) {
		if Stage(g.Wave) > stage {
			t.Fatalf("match already past stage %d (now on wave %d)", stage, g.Wave)
		}
		if guard++; guard > 100*stage {
			t.Fatalf("runaway wave advance while seeking stage %d finale", stage)
		}
		g.startWave()
	}
	if len(g.Enemies) != 1 || g.Enemies[0].Type != EnemyStageBoss {
		t.Fatalf("stage %d finale should hold exactly one stage boss, got %d enemies",
			stage, len(g.Enemies))
	}
}

// idleBossFight puts both ships in an unkillable idle state so a boss fight
// can be observed without eliminations or player fire.
func idleBossFight(g *Game) {
	for _, s := range g.Ships {
		s.InvulnT = 1e6
	}
}

func runTicks(g *Game, secs float64) {
	n := int(secs / TickDT)
	for i := 0; i < n; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
}

// TestBossVariantsCycle verifies the archetypes cycle with the stage: the
// four patterns repeat in order across at least two full loops.
func TestBossVariantsCycle(t *testing.T) {
	g := NewGame(11)
	g.startMatch(ModeTwoPlayer)
	want := []int{bossStinger, bossWarden, bossLancer, bossPrism}
	for stage := 1; stage <= 9; stage++ {
		advanceToBossForStage(t, g, stage)
		b := g.Enemies[0]
		if wantVariant := want[(stage-1)%len(want)]; b.bossVariant != wantVariant {
			t.Errorf("stage %d boss variant = %d, want %d", stage, b.bossVariant, wantVariant)
		}
	}
}

// TestBossDifficultyHP verifies bosses get tougher with difficulty — more
// durability at the same stage — and that two-player rides the medium
// baseline. Ordering must hold strictly at every stage checked.
func TestBossDifficultyHP(t *testing.T) {
	hpAt := func(d Difficulty) int {
		t.Helper()
		g := NewGame(5)
		g.startMatch(ModeSingle, d)
		advanceToBossForStage(t, g, 3)
		return g.Enemies[0].MaxHP
	}
	easy, medium, hard := hpAt(DifficultyEasy), hpAt(DifficultyMedium), hpAt(DifficultyHard)
	if !(easy < medium && medium < hard) {
		t.Errorf("stage-3 boss HP easy=%d medium=%d hard=%d, want easy<medium<hard",
			easy, medium, hard)
	}

	g := NewGame(5)
	g.startMatch(ModeTwoPlayer)
	advanceToBossForStage(t, g, 3)
	if got := g.Enemies[0].MaxHP; got != medium {
		t.Errorf("two-player boss HP = %d, want medium baseline %d", got, medium)
	}
}

// TestBossCadenceOrders verifies attack frequency scales with difficulty:
// over the same window, Easy fires the fewest shots and Hard the most. The
// window spans many full bursts per tier, so a partial burst landing on the
// window edge cannot flip the ordering. The CPU rival is deactivated so
// every counted shot is the boss's.
func TestBossCadenceOrders(t *testing.T) {
	firedOver := func(d Difficulty) int {
		t.Helper()
		g := NewGame(3)
		g.startMatch(ModeSingle, d)
		advanceToBossForStage(t, g, 1)
		idleBossFight(g)
		g.Ships[1].IsCPU = false // rival guns would pollute the count
		before := g.EnemyShotsFired
		runTicks(g, 15.0)
		return g.EnemyShotsFired - before
	}
	easy, medium, hard := firedOver(DifficultyEasy), firedOver(DifficultyMedium), firedOver(DifficultyHard)
	if !(easy < medium && medium < hard) {
		t.Errorf("boss shots in 15s: easy=%d medium=%d hard=%d, want easy<medium<hard",
			easy, medium, hard)
	}
}

// TestWardenRingGap checks the Warden's signature hazard: every ring is a
// full circle of evenly spaced shots minus exactly one slot, leaving one
// readable gap (~2x the normal spacing) amid uniform spacing.
func TestWardenRingGap(t *testing.T) {
	g := NewGame(7)
	g.startMatch(ModeTwoPlayer)
	advanceToBossForStage(t, g, 2)
	idleBossFight(g)
	g.Bullets = g.Bullets[:0]

	runTicks(g, TickDT) // the first ring leaves on the opening tick
	boss := g.Enemies[0]
	if boss.bossVariant != bossWarden {
		t.Fatalf("stage-2 boss variant = %d, want warden", boss.bossVariant)
	}
	if len(g.Bullets) != wardenRingCount-1 {
		t.Fatalf("first ring fired %d bullets, want %d (one slot missing)",
			len(g.Bullets), wardenRingCount-1)
	}

	as := make([]float64, 0, len(g.Bullets))
	for _, b := range g.Bullets {
		as = append(as, math.Atan2(b.VY, b.VX))
	}
	// Sort, then walk the circle measuring angular gaps.
	for i := 1; i < len(as); i++ {
		for j := i; j > 0 && as[j-1] > as[j]; j-- {
			as[j-1], as[j] = as[j], as[j-1]
		}
	}
	normal := 2 * math.Pi / float64(wardenRingCount)
	bigGaps := 0
	for i, a := range as {
		next := as[(i+1)%len(as)]
		d := next - a
		if i == len(as)-1 {
			d += 2 * math.Pi // wrap-around gap
		}
		switch {
		case d > normal*1.5:
			bigGaps++
			if math.Abs(d-normal*2) > 0.05 {
				t.Errorf("ring gap = %.3f rad, want ~%.3f (two slots wide)", d, normal*2)
			}
		case math.Abs(d-normal) > 0.05:
			t.Errorf("ring spacing = %.3f rad, want ~%.3f", d, normal)
		}
	}
	if bigGaps != 1 {
		t.Errorf("ring has %d oversized gaps, want exactly 1", bigGaps)
	}
}

// TestLancerCharges verifies the Lancer dips deep into the ship lane during
// its charge and snaps back to hover height afterwards.
func TestLancerCharges(t *testing.T) {
	g := NewGame(13)
	g.startMatch(ModeTwoPlayer)
	advanceToBossForStage(t, g, 3)
	idleBossFight(g)
	boss := g.Enemies[0]
	if boss.bossVariant != bossLancer {
		t.Fatalf("stage-3 boss variant = %d, want lancer", boss.bossVariant)
	}

	deep, returned, maxY := false, false, math.Inf(-1)
	for i := 0; i < int(12/TickDT); i++ {
		g.Update(TickDT, Input{}, Input{})
		maxY = math.Max(maxY, boss.Y)
		if boss.Y > stageBossY+300 {
			deep = true
		}
		if deep && boss.Y < stageBossY+60 {
			returned = true
			break
		}
	}
	if !deep {
		t.Error("lancer never charged below stageBossY+300")
	}
	if !returned {
		t.Error("lancer never returned to hover height after charging")
	}
	if maxY > lanceDiveY+1 {
		t.Errorf("lancer dove to Y=%.1f, deeper than lanceDiveY=%.1f", maxY, lanceDiveY)
	}
}

// TestPrismSpiralArm verifies the Prism's even phase rains shots whose
// velocity angles advance by the fixed spiral step from shot to shot — a
// steadily rotating arm of fire.
func TestPrismSpiralArm(t *testing.T) {
	g := NewGame(17)
	g.startMatch(ModeTwoPlayer)
	advanceToBossForStage(t, g, 4)
	idleBossFight(g)
	boss := g.Enemies[0]
	if boss.bossVariant != bossPrism {
		t.Fatalf("stage-4 boss variant = %d, want prism", boss.bossVariant)
	}

	// Reset the bullet list every tick so whatever remains afterwards is
	// exactly what fired during that tick, in spawn order.
	var seq []float64
	total := 0
	for i := 0; i < int(10/TickDT); i++ {
		g.Bullets = g.Bullets[:0]
		g.Update(TickDT, Input{}, Input{})
		for _, b := range g.Bullets {
			seq = append(seq, math.Atan2(b.VY, b.VX))
			total++
		}
	}
	if boss.Dead {
		t.Fatal("prism should survive 10s of idle play")
	}
	if total < 40 {
		t.Errorf("prism fired %d shots in 10s, want steady pressure (>= 40)", total)
	}

	steps := 0
	for i := 1; i < len(seq); i++ {
		d := math.Abs(seq[i] - seq[i-1])
		if d > math.Pi {
			d = 2*math.Pi - d
		}
		if math.Abs(d-prismSpiralStep) < 0.03 {
			steps++
		}
	}
	if steps < 10 {
		t.Errorf("found %d consecutive shot pairs stepping by %.2f rad, want >= 10 "+
			"(the rotating spiral arm)", steps, prismSpiralStep)
	}
}
