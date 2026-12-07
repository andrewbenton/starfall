package game

import (
	"math"
	"testing"
)

func TestClamp(t *testing.T) {
	if clamp(5, 0, 10) != 5 || clamp(-1, 0, 10) != 0 || clamp(11, 0, 10) != 10 {
		t.Fatal("clamp misbehaved")
	}
}

func TestMoveToward(t *testing.T) {
	// Unit step toward (3,4), distance 5.
	x, y := moveToward(0, 0, 3, 4, 1)
	if math.Abs(x-0.6) > 1e-9 || math.Abs(y-0.8) > 1e-9 {
		t.Fatalf("moveToward got (%v, %v), want (0.6, 0.8)", x, y)
	}
	// Overshooting step snaps onto the target.
	x, y = moveToward(0, 0, 1, 0, 5)
	if x != 1 || y != 0 {
		t.Fatalf("moveToward snap got (%v, %v), want (1, 0)", x, y)
	}
	// Zero-distance call is a no-op.
	x, y = moveToward(2, 3, 2, 3, 1)
	if x != 2 || y != 3 {
		t.Fatalf("moveToward zero-dist got (%v, %v)", x, y)
	}
}

func TestBezier(t *testing.T) {
	cases := []struct{ t, x, y float64 }{
		{0, 0, 0},
		{1, 10, 0},
		{0.5, 5, 2.5},
	}
	for _, c := range cases {
		x, y := bezier(0, 0, 5, 5, 10, 0, c.t)
		if math.Abs(x-c.x) > 1e-9 || math.Abs(y-c.y) > 1e-9 {
			t.Fatalf("bezier(%v) got (%v, %v), want (%v, %v)", c.t, x, y, c.x, c.y)
		}
	}
}

func TestCirclesHit(t *testing.T) {
	if !CirclesHit(0, 0, 5, 8, 0, 5) { // touching counts
		t.Fatal("touching circles should hit")
	}
	if !CirclesHit(0, 0, 5, 1, 1, 5) {
		t.Fatal("overlapping circles should hit")
	}
	if CirclesHit(0, 0, 5, 10.1, 0, 5) {
		t.Fatal("separated circles should not hit")
	}
	if !CirclesHit(0, 0, 100, 1, 1, 1) {
		t.Fatal("contained circle should hit")
	}
}

func TestRandDeterministic(t *testing.T) {
	a, b := NewRand(42), NewRand(42)
	for i := 0; i < 100; i++ {
		if a.Float() != b.Float() {
			t.Fatalf("same seed diverged at draw %d", i)
		}
	}
	c := NewRand(43)
	same := true
	for i := 0; i < 20; i++ {
		if c.Float() != a.Float() {
			same = false
			break
		}
	}
	if same {
		t.Fatal("different seeds produced identical streams")
	}
}

func TestTriJitterRange(t *testing.T) {
	r := NewRand(9)
	for i := 0; i < 1000; i++ {
		v := r.TriJitter()
		if v < -1 || v > 1 {
			t.Fatalf("TriJitter out of range: %v", v)
		}
	}
}
