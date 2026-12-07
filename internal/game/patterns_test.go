package game

import (
	"math"
	"testing"
)

// patternGame returns a two-player match in progress with a live wave 1.
func patternGame(t *testing.T) *Game {
	t.Helper()
	g := NewGame(7)
	g.startMatch(ModeTwoPlayer)
	if len(g.Enemies) == 0 {
		t.Fatal("expected wave 1 enemies after startMatch")
	}
	return g
}

func enemiesOfType(g *Game, typ EnemyType) []*Enemy {
	var out []*Enemy
	for _, e := range g.Enemies {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

// TestWeevilDiveWeaves samples each type's dive and counts how many times
// it crosses its own dive line laterally. The weevil's serpentine must
// oscillate several times; the grunt's single Bezier arc may bend at most
// once (a quadratic minus a linear function has at most one non-trivial
// root).
func TestWeevilDiveWeaves(t *testing.T) {
	flips := func(typ EnemyType) int {
		g := patternGame(t)
		e := enemiesOfType(g, typ)[0]
		e.State = EnemyInFormation
		e.X, e.Y = g.slotTarget(e)
		g.launchDive(e, g.Ships[0])
		prev, n := 0, 0
		steps := int(e.diveDur / TickDT)
		for i := 1; i <= steps; i++ {
			f := float64(i) / float64(steps)
			x, _ := e.divePos(f)
			line := e.diveP0X + (e.diveP2X-e.diveP0X)*f
			off := x - line
			s := 0
			switch {
			case off > 1e-6:
				s = 1
			case off < -1e-6:
				s = -1
			}
			if s != 0 && prev != 0 && s != prev {
				n++
			}
			if s != 0 {
				prev = s
			}
		}
		return n
	}
	if w := flips(EnemyWeevil); w < 3 {
		t.Errorf("weevil dive crossed its line %d times, want >= 3 (serpentine)", w)
	}
	if gn := flips(EnemyGrunt); gn > 2 {
		t.Errorf("grunt dive crossed its line %d times, want <= 2 (single arc)", gn)
	}
}

// TestBossDiveSweepsWide checks the boss's sweep endpoints: it finishes at
// mid-arena height in one of the side bands, while grunts and weevils still
// exit off the bottom.
func TestBossDiveSweepsWide(t *testing.T) {
	g := patternGame(t)
	e := enemiesOfType(g, EnemyBoss)[0]
	g.launchDive(e, g.Ships[0])
	wantY := WorldHeight * 0.72
	if math.Abs(e.diveP2Y-wantY) > 41 {
		t.Errorf("boss dive ends at y=%v, want mid-arena sweep near %v", e.diveP2Y, wantY)
	}
	if !(e.diveP2X <= 240 || e.diveP2X >= WorldWidth-240) {
		t.Errorf("boss dive x=%v is not in a side sweep band", e.diveP2X)
	}
	for _, typ := range []EnemyType{EnemyGrunt, EnemyWeevil} {
		e2 := enemiesOfType(g, typ)[0]
		g.launchDive(e2, g.Ships[0])
		if e2.diveP2Y != WorldHeight+80 {
			t.Errorf("%v dive ends at y=%v, want bottom exit %v", typ, e2.diveP2Y, WorldHeight+80)
		}
	}
}

// TestFormationOffsets verifies the formation behavior of each type:
// weevils wiggle around their slot, grunts hold it exactly, and bosses
// march side to side in sync as a row.
func TestFormationOffsets(t *testing.T) {
	g := patternGame(t)
	g.Time = 0
	weevil := enemiesOfType(g, EnemyWeevil)[0]
	grunt := enemiesOfType(g, EnemyGrunt)[0]
	bosses := enemiesOfType(g, EnemyBoss)
	if len(bosses) < 2 {
		t.Fatal("expected at least two bosses in the front row")
	}

	// Weevil wiggle: amplitude and direction changes over ~4s.
	signs, prev, maxDev := 0, 0, 0.0
	for i := 0; i < 240; i++ {
		g.Time += TickDT
		ox, _ := g.formationOffset(weevil)
		if math.Abs(ox) > maxDev {
			maxDev = math.Abs(ox)
		}
		s := 0
		switch {
		case ox > 0.5:
			s = 1
		case ox < -0.5:
			s = -1
		}
		if s != 0 && prev != 0 && s != prev {
			signs++
		}
		if s != 0 {
			prev = s
		}
	}
	if maxDev < 8 {
		t.Errorf("weevil wiggle amplitude %v too small", maxDev)
	}
	if signs < 2 {
		t.Errorf("weevil wiggle changed direction %d times, want >= 2", signs)
	}

	// Grunt: no offset at all.
	if ox, oy := g.formationOffset(grunt); ox != 0 || oy != 0 {
		t.Errorf("grunt formation offset = (%v, %v), want (0, 0)", ox, oy)
	}

	// Bosses march in sync and actually move.
	ox0, oy0 := g.formationOffset(bosses[0])
	ox1, oy1 := g.formationOffset(bosses[1])
	if ox0 != ox1 || oy0 != oy1 {
		t.Errorf("boss row not marching in sync: %v vs %v", ox0, ox1)
	}
	maxMarch := 0.0
	for i := 0; i < 600; i++ { // one full 2π/0.7 period plus slack
		g.Time += TickDT
		ox, _ := g.formationOffset(bosses[0])
		if math.Abs(ox) > maxMarch {
			maxMarch = math.Abs(ox)
		}
	}
	if maxMarch < 30 {
		t.Errorf("boss march amplitude %v too small", maxMarch)
	}
}

// TestDiveStartsAtCurrentPosition pins the dive-start invariant: every
// type's path begins at the enemy's current position, so divePos(0) == P0
// exactly. (The weevil's weave used to start at amp*sin(phase), which
// teleported it sideways the instant a dive launched.)
func TestDiveStartsAtCurrentPosition(t *testing.T) {
	g := patternGame(t)
	for _, typ := range []EnemyType{EnemyGrunt, EnemyWeevil, EnemyBoss} {
		e := enemiesOfType(g, typ)[0]
		e.State = EnemyInFormation
		e.X, e.Y = g.slotTarget(e)
		g.launchDive(e, g.Ships[0])
		x, y := e.divePos(0)
		if x != e.diveP0X || y != e.diveP0Y {
			t.Errorf("%v divePos(0) = (%v, %v), want the launch position (%v, %v)",
				typ, x, y, e.diveP0X, e.diveP0Y)
		}
	}
}
