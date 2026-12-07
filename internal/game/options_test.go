package game

import "testing"

func TestOptionsAdjustMaxFPSCycles(t *testing.T) {
	o := DefaultOptions()
	for _, want := range []int{30, 60, 120, 0} {
		o.Adjust(OptMaxFPS, +1)
		if o.MaxFPS != want {
			t.Fatalf("MaxFPS = %d, want %d", o.MaxFPS, want)
		}
	}
	o.Adjust(OptMaxFPS, -1) // wraps backward
	if o.MaxFPS != 120 {
		t.Fatalf("MaxFPS = %d, want 120 after backward wrap", o.MaxFPS)
	}
}

func TestOptionsAdjustToggles(t *testing.T) {
	o := DefaultOptions()
	o.Adjust(OptShowFPS, +1)
	if !o.ShowFPS {
		t.Fatal("ShowFPS should be on after +1")
	}
	o.Adjust(OptShowFPS, -1)
	if o.ShowFPS {
		t.Fatal("ShowFPS should toggle back off")
	}
	o.Adjust(OptColorblind, +1)
	if !o.Colorblind {
		t.Fatal("Colorblind should be on after +1")
	}
	o.Adjust(OptColorblind, -1)
	if o.Colorblind {
		t.Fatal("Colorblind should toggle back off")
	}
}

func TestOptionsVolumeCycles(t *testing.T) {
	o := DefaultOptions()
	if o.MusicVol != len(VolChoices)-1 || o.SfxVol != len(VolChoices)-1 {
		t.Fatalf("default volumes = %d/%d, want full/full", o.MusicVol, o.SfxVol)
	}
	for _, want := range []int{0, 1, 2, 0} {
		o.Adjust(OptMusicVol, +1)
		if o.MusicVol != want {
			t.Fatalf("MusicVol = %d, want %d", o.MusicVol, want)
		}
	}
	o.Adjust(OptSfxVol, -1) // FULL steps back to LOW
	if o.SfxVol != 1 {
		t.Fatalf("SfxVol = %d, want 1 after backward step", o.SfxVol)
	}
}

func TestOptionsNavigation(t *testing.T) {
	g := NewGame(1)
	g.HandleAction(ActionOptions)
	if g.State != StateOptions {
		t.Fatalf("state = %v, want Options", g.State)
	}
	if g.OptCursor() != 0 {
		t.Fatalf("cursor = %d, want 0 on entry", g.OptCursor())
	}
	g.HandleAction(ActionOptNext)
	g.HandleAction(ActionOptNext)
	g.HandleAction(ActionOptNext)
	if g.OptCursor() != 3 {
		t.Fatalf("cursor = %d, want 3", g.OptCursor())
	}
	g.HandleAction(ActionOptNext)
	if g.OptCursor() != NumOptions-1 {
		t.Fatalf("cursor = %d, want %d", g.OptCursor(), NumOptions-1)
	}
	g.HandleAction(ActionOptNext) // wraps forward
	if g.OptCursor() != 0 {
		t.Fatalf("cursor = %d, want 0 after forward wrap", g.OptCursor())
	}
	g.HandleAction(ActionOptPrev) // wraps backward to the last row
	if g.OptCursor() != NumOptions-1 {
		t.Fatalf("cursor = %d, want %d", g.OptCursor(), NumOptions-1)
	}
	g.HandleAction(ActionOptInc) // sfx volume row: FULL wraps to OFF
	if g.Options.SfxVol != 0 {
		t.Fatalf("SfxVol = %d, want 0 (off) after wrap", g.Options.SfxVol)
	}
	g.HandleAction(ActionOptDec) // OFF wraps back to FULL
	if g.Options.SfxVol != len(VolChoices)-1 {
		t.Fatalf("SfxVol = %d, want full after backward wrap", g.Options.SfxVol)
	}
	g.HandleAction(ActionBackToMenu)
	if g.State != StateMenu {
		t.Fatalf("state = %v, want Menu", g.State)
	}
}

// TestOptionsAreSimInert pins the contract that options never touch the
// deterministic simulation: same seed and inputs with different options must
// produce identical checksums, and starting a match must preserve them.
func TestOptionsAreSimInert(t *testing.T) {
	run := func(mutate func(*Options)) uint64 {
		g := NewGame(42)
		mutate(&g.Options)
		g.HandleAction(ActionSelectTwoPlayer)
		in := Input{Right: true, Fire: true}
		for i := 0; i < 600; i++ {
			g.Update(TickDT, in, in)
		}
		return g.Checksum()
	}
	base := run(func(*Options) {})
	changed := run(func(o *Options) {
		o.Colorblind = true
		o.MaxFPS = 30
		o.ShowFPS = true
		o.MusicVol = 1
		o.SfxVol = 0
	})
	if base != changed {
		t.Fatalf("checksums differ with options set (%d vs %d)", base, changed)
	}

	g := NewGame(7)
	g.Options.Colorblind = true
	g.HandleAction(ActionSelectTwoPlayer)
	if !g.Options.Colorblind {
		t.Fatal("startMatch must not reset options")
	}
}

// TestShotCounters pins the observables the web layer edge-detects to play
// shot sounds: human fire counts as friendly, enemy and CPU fire count as
// enemy, and the counters are cumulative across matches.
func TestShotCounters(t *testing.T) {
	g := NewGame(3)
	g.HandleAction(ActionSelectTwoPlayer)

	g.fireShip(g.Ships[0])
	if g.PlayerShotsFired != 1 {
		t.Fatalf("PlayerShotsFired = %d, want 1", g.PlayerShotsFired)
	}
	if g.EnemyShotsFired != 0 {
		t.Fatalf("EnemyShotsFired = %d, want 0", g.EnemyShotsFired)
	}

	g.spawnBullet(-1, true, 100, 100, 0, 60)
	if g.EnemyShotsFired != 1 {
		t.Fatalf("EnemyShotsFired = %d, want 1 after enemy shot", g.EnemyShotsFired)
	}

	cpu := &Ship{ID: 1, IsCPU: true}
	g.Ships = append(g.Ships, cpu)
	g.fireShip(cpu)
	if g.EnemyShotsFired != 2 {
		t.Fatalf("EnemyShotsFired = %d, want 2 after CPU shot", g.EnemyShotsFired)
	}
	if g.PlayerShotsFired != 1 {
		t.Fatalf("PlayerShotsFired = %d, want 1 (CPU is not friendly)", g.PlayerShotsFired)
	}

	g.startMatch(ModeTwoPlayer)
	if g.PlayerShotsFired != 1 || g.EnemyShotsFired != 2 {
		t.Fatalf("counters must survive a restart: player=%d enemy=%d",
			g.PlayerShotsFired, g.EnemyShotsFired)
	}
}
