package game

import (
	"math"
	"testing"
)

// newTestMatch starts a match directly, bypassing the menu flow.
func newTestMatch(mode Mode, d Difficulty, seed int64) *Game {
	g := NewGame(seed)
	g.startMatch(mode, d)
	return g
}

func TestStartMatchShips(t *testing.T) {
	g := newTestMatch(ModeSingle, DifficultyEasy, 1)
	if len(g.Ships) != 2 {
		t.Fatalf("expected 2 ships, got %d", len(g.Ships))
	}
	if g.Ships[0].IsCPU {
		t.Fatal("ship 0 must be the human player")
	}
	if !g.Ships[1].IsCPU || g.Ships[1].brain == nil {
		t.Fatal("single-player ship 1 must be a CPU rival with a brain")
	}
	if g.Wave != 1 || g.State != StatePlaying {
		t.Fatalf("expected wave 1 playing, got wave %d state %v", g.Wave, g.State)
	}
	if len(g.Enemies) != g.waveSize(1) {
		t.Fatalf("wave 1 should spawn %d enemies, got %d", g.waveSize(1), len(g.Enemies))
	}

	g2 := newTestMatch(ModeTwoPlayer, DifficultyEasy, 1)
	if g2.Ships[1].IsCPU || g2.Ships[1].brain != nil {
		t.Fatal("two-player ship 1 must be human")
	}
}

func TestMenuFlow(t *testing.T) {
	g := NewGame(7)
	if g.State != StateMenu {
		t.Fatalf("new game should sit at the menu, got %v", g.State)
	}
	g.HandleAction(ActionSelectSingle)
	if g.State != StateDifficulty {
		t.Fatalf("expected difficulty screen, got %v", g.State)
	}
	g.HandleAction(ActionBackToMenu)
	if g.State != StateMenu {
		t.Fatalf("back should return to menu, got %v", g.State)
	}
	g.HandleAction(ActionSelectTwoPlayer)
	if g.State != StatePlaying || g.Mode != ModeTwoPlayer {
		t.Fatalf("expected two-player match, got state %v mode %v", g.State, g.Mode)
	}

	// Pause freezes the simulation; unpause resumes it.
	g.HandleAction(ActionPause)
	if g.State != StatePaused {
		t.Fatalf("expected paused, got %v", g.State)
	}
	t0 := g.Time
	g.Update(TickDT, Input{Fire: true}, Input{})
	if g.Time != t0 {
		t.Fatal("time advanced while paused")
	}
	g.HandleAction(ActionPause)
	if g.State != StatePlaying {
		t.Fatalf("expected playing after unpause, got %v", g.State)
	}
}

// TestPauseMenuOptionsAndQuit covers the pause menu's extra rows: options
// can be adjusted mid-match and going back returns to the pause screen,
// while quitting to the menu abandons the match.
func TestPauseMenuOptionsAndQuit(t *testing.T) {
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 1)

	// Options opened from the pause screen return there, not to the menu.
	g.HandleAction(ActionPause)
	g.HandleAction(ActionOptions)
	if g.State != StateOptions {
		t.Fatalf("expected options from pause, got %v", g.State)
	}
	if g.OptCursor() != 0 {
		t.Fatalf("options should open on row 0, got %d", g.OptCursor())
	}
	if !g.MusicDucked() {
		t.Fatal("music should stay ducked while options are open from a pause")
	}
	// Adjustments apply as usual: row 0 is the frame-rate cap (0 -> 30).
	g.HandleAction(ActionOptInc)
	if g.Options.MaxFPS != 30 {
		t.Fatalf("option adjust from pause failed: MaxFPS = %d", g.Options.MaxFPS)
	}
	g.HandleAction(ActionBackToMenu)
	if g.State != StatePaused {
		t.Fatalf("options from pause should return to pause, got %v", g.State)
	}
	if !g.MusicDucked() {
		t.Fatal("music should stay ducked while paused")
	}

	// Resuming still works, and the setting survived the round trip.
	g.HandleAction(ActionPause)
	if g.State != StatePlaying || g.Options.MaxFPS != 30 {
		t.Fatalf("resume failed: state %v MaxFPS %d", g.State, g.Options.MaxFPS)
	}
	if g.MusicDucked() {
		t.Fatal("music should play while playing")
	}

	// Quitting to the menu from the pause screen abandons the match.
	g.HandleAction(ActionPause)
	g.HandleAction(ActionBackToMenu)
	if g.State != StateMenu {
		t.Fatalf("quit to menu failed, got %v", g.State)
	}

	// The options screen opened from the menu still returns to the menu.
	g.HandleAction(ActionOptions)
	g.HandleAction(ActionBackToMenu)
	if g.State != StateMenu {
		t.Fatalf("options from menu should return to menu, got %v", g.State)
	}
}

func TestDifficultySelection(t *testing.T) {
	for _, tc := range []struct {
		action Action
		want   Difficulty
	}{
		{ActionSelectEasy, DifficultyEasy},
		{ActionSelectMedium, DifficultyMedium},
		{ActionSelectHard, DifficultyHard},
	} {
		g := NewGame(1)
		g.HandleAction(ActionSelectSingle)
		g.HandleAction(tc.action)
		if g.State != StatePlaying || g.Difficulty != tc.want {
			t.Fatalf("action %v: got state %v difficulty %v", tc.action, g.State, g.Difficulty)
		}
	}
}

func TestShipMovementClamped(t *testing.T) {
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 1)
	g.diveTimer = 1e9 // no divers: keep the test ship alive
	in := Input{Right: true, Down: true}
	for i := 0; i < 600; i++ {
		g.Update(TickDT, in, Input{})
	}
	s := g.Ships[0]
	if s.X != WorldWidth-ShipMarginX || s.Y != ShipMaxY {
		t.Fatalf("ship not clamped to bottom-right: (%v, %v)", s.X, s.Y)
	}

	g2 := newTestMatch(ModeTwoPlayer, DifficultyEasy, 1)
	g2.diveTimer = 1e9
	in2 := Input{Left: true, Up: true}
	for i := 0; i < 600; i++ {
		g2.Update(TickDT, in2, Input{})
	}
	s2 := g2.Ships[0]
	if s2.X != ShipMarginX || s2.Y != ShipMinY {
		t.Fatalf("ship not clamped to top-left: (%v, %v)", s2.X, s2.Y)
	}
}

func TestDiagonalSpeedNormalized(t *testing.T) {
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 1)
	x0 := g.Ships[0].X
	g.Update(TickDT, Input{Right: true}, Input{})
	cardinal := g.Ships[0].X - x0

	g2 := newTestMatch(ModeTwoPlayer, DifficultyEasy, 1)
	y0 := g2.Ships[0].Y
	g2.Update(TickDT, Input{Right: true, Up: true}, Input{})
	dx := g2.Ships[0].X - x0
	dy := y0 - g2.Ships[0].Y
	diag := math.Hypot(dx, dy)

	if math.Abs(diag-cardinal) > 1e-9 {
		t.Fatalf("diagonal speed %v != cardinal speed %v", diag, cardinal)
	}
}

func TestFireCooldownAndCap(t *testing.T) {
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 1)
	g.diveTimer = 1e9
	fire := Input{Fire: true}

	// Cooldown is 0.22s (~13 ticks): two ticks of held fire yield one shot.
	g.Update(TickDT, fire, Input{})
	if n := g.bulletsFor(0); n != 1 {
		t.Fatalf("expected 1 bullet after 1 shot, got %d", n)
	}
	g.Update(TickDT, fire, Input{})
	if n := g.bulletsFor(0); n != 1 {
		t.Fatalf("fired again during cooldown: %d alive", n)
	}
	// After the cooldown elapses (~14 ticks), the second shot lands.
	for i := 0; i < 13; i++ {
		g.Update(TickDT, fire, Input{})
	}
	if n := g.bulletsFor(0); n != 2 {
		t.Fatalf("expected 2 bullets after cooldown, got %d", n)
	}
	// Cap holds: no third shot while two are alive.
	g.Update(TickDT, fire, Input{})
	if n := g.bulletsFor(0); n != ShipMaxBullets {
		t.Fatalf("bullet cap violated: %d alive", n)
	}

	// Over the next 200 ticks (~3.3s) the cap and cooldown must still allow
	// steady fire as bullets expire off-screen.
	idBefore := g.nextBulletID
	for i := 0; i < 200; i++ {
		g.Update(TickDT, fire, Input{})
		if n := g.bulletsFor(0); n > ShipMaxBullets {
			t.Fatalf("bullet cap violated mid-run: %d alive", n)
		}
	}
	if shots := g.nextBulletID - idBefore; shots < 5 {
		t.Fatalf("expected >=5 shots over 3.3s of held fire, got %d", shots)
	}
}

func TestBulletCulledOffscreen(t *testing.T) {
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 1)
	g.diveTimer = 1e9
	g.Update(TickDT, Input{Fire: true}, Input{})
	if len(g.Bullets) == 0 {
		t.Fatal("expected a bullet")
	}
	for i := 0; i < 200; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	if len(g.Bullets) != 0 {
		t.Fatalf("off-screen bullets were not culled: %d remain", len(g.Bullets))
	}
}

func TestFormationTracksSway(t *testing.T) {
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 1)
	g.diveTimer = 1e9 // no dives: every enemy must sit in formation
	for i := 0; i < 300; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	for _, e := range g.Enemies {
		if e.State != EnemyInFormation {
			t.Fatalf("enemy %d stuck in state %v after 5s", e.ID, e.State)
		}
		// Formation targets include per-type offsets (weevil wiggle, boss
		// march); see patterns.go.
		x, y := g.slotTarget(e)
		if math.Abs(e.X-x) > 1e-6 || math.Abs(e.Y-y) > 1e-6 {
			t.Fatalf("enemy %d drifted from slot: (%v,%v) vs (%v,%v)", e.ID, e.X, e.Y, x, y)
		}
	}
}

func TestDiveCycleAndFire(t *testing.T) {
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 3)
	g.diveTimer = 1e9
	for _, s := range g.Ships {
		s.InvulnT = 1e6 // rams must not end the dive under test
	}
	for i := 0; i < 300; i++ {
		g.Update(TickDT, Input{}, Input{})
	}

	g.tryLaunchDive()
	var diver *Enemy
	for _, e := range g.Enemies {
		if e.State == EnemyDiving {
			diver = e
			break
		}
	}
	if diver == nil {
		t.Fatal("tryLaunchDive did not launch a diver")
	}

	returned := false
	maxEnemyBullets := 0
	for i := 0; i < 600 && !returned; i++ {
		g.Update(TickDT, Input{}, Input{})
		n := 0
		for _, b := range g.Bullets {
			if b.FromEnemy {
				n++
			}
		}
		if n > maxEnemyBullets {
			maxEnemyBullets = n
		}
		if diver.State == EnemyInFormation {
			returned = true
		}
	}
	if !returned {
		t.Fatal("diver never returned to formation within 10s")
	}
	if maxEnemyBullets == 0 {
		t.Fatal("diver never fired during its attack run")
	}
}

func TestBulletKillScores(t *testing.T) {
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 5)
	g.diveTimer = 1e9
	g.Enemies = []*Enemy{{
		ID: 0, Type: EnemyGrunt, State: EnemyInFormation, Active: true,
		X: g.Ships[0].X, Y: 300,
	}}
	g.fireShip(g.Ships[0])
	for i := 0; i < 120; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	if g.Ships[0].Score != EnemyGrunt.Points() {
		t.Fatalf("score = %d, want %d", g.Ships[0].Score, EnemyGrunt.Points())
	}
	if g.Ships[0].Kills != 1 {
		t.Fatalf("kills = %d, want 1", g.Ships[0].Kills)
	}
	if len(g.Enemies) != 0 {
		t.Fatalf("dead enemy was not removed: %d remain", len(g.Enemies))
	}
}

func TestEnemyBulletHitAndInvulnerability(t *testing.T) {
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 9)
	g.diveTimer = 1e9
	s := g.Ships[0]
	s.InvulnT = 0

	g.spawnBullet(-1, true, s.X, s.Y-100, 0, EnemyBulletSpeed)
	for i := 0; i < 60; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	if s.Lives != ShipStartLives-1 {
		t.Fatalf("lives = %d, want %d", s.Lives, ShipStartLives-1)
	}
	if s.State != ShipWaitingRespawn {
		t.Fatalf("state = %v, want waiting respawn", s.State)
	}

	// Respawn after the delay, with invulnerability.
	for i := 0; i < 120; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	if s.State != ShipActive || s.InvulnT <= 0 {
		t.Fatalf("expected active+invulnerable after respawn, got state %v invuln %v", s.State, s.InvulnT)
	}

	// Invulnerable ships take no damage.
	g.spawnBullet(-1, true, s.X, s.Y-100, 0, EnemyBulletSpeed)
	for i := 0; i < 60; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	if s.Lives != ShipStartLives-1 {
		t.Fatalf("invulnerable ship lost a life: %d", s.Lives)
	}

	// Once invulnerability ends, the next hit lands.
	s.InvulnT = 0
	g.spawnBullet(-1, true, s.X, s.Y-100, 0, EnemyBulletSpeed)
	for i := 0; i < 60; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	if s.Lives != ShipStartLives-2 {
		t.Fatalf("lives = %d, want %d", s.Lives, ShipStartLives-2)
	}
}

func TestGameOverWhenHumansEliminated(t *testing.T) {
	g := newTestMatch(ModeSingle, DifficultyEasy, 11)
	g.diveTimer = 1e9
	p1 := g.Ships[0]
	p1.Lives = 1
	p1.InvulnT = 0
	g.spawnBullet(-1, true, p1.X, p1.Y-60, 0, EnemyBulletSpeed)
	for i := 0; i < 120; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	if p1.State != ShipEliminated {
		t.Fatalf("P1 state = %v, want eliminated", p1.State)
	}
	if g.State != StateGameOver {
		t.Fatalf("game state = %v, want game over (even with CPU alive)", g.State)
	}
	// The eliminated ship is stamped with the sim time of its death, and a
	// still-alive rival is not.
	if p1.ElimT <= 0 {
		t.Fatalf("eliminated ship has no elimination time: %v", p1.ElimT)
	}
	if g.Ships[1].ElimT != 0 {
		t.Fatalf("alive rival has elimination time %v, want 0", g.Ships[1].ElimT)
	}
	// The false-win regression: the human ran out of lives first, so the
	// rival takes the match even though the human may be ahead on score.
	p1.Score = 99999
	if w := g.Winner(); w.ID != 1 {
		t.Fatalf("winner = ship %d, want the surviving rival (ship 1)", w.ID)
	}
}

func TestWaveAdvance(t *testing.T) {
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 13)
	g.Enemies = nil
	g.Update(TickDT, Input{}, Input{})
	if g.State != StateWaveClear {
		t.Fatalf("state = %v, want wave clear", g.State)
	}
	for i := 0; i < 200; i++ {
		g.Update(TickDT, Input{}, Input{})
	}
	if g.State != StatePlaying || g.Wave != 2 {
		t.Fatalf("expected wave 2 playing, got state %v wave %d", g.State, g.Wave)
	}
	if len(g.Enemies) != g.waveSize(2) {
		t.Fatalf("wave 2 spawned %d enemies, want %d", len(g.Enemies), g.waveSize(2))
	}
}

func TestStandings(t *testing.T) {
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 1)
	g.Ships[0].Score = 100
	g.Ships[1].Score = 500
	if st := g.Standings(); st[0].ID != 1 {
		t.Fatalf("higher score should lead, got ID %d", st[0].ID)
	}
	g.Ships[0].Score = 100
	g.Ships[0].Kills = 5
	g.Ships[1].Score = 100
	g.Ships[1].Kills = 2
	if st := g.Standings(); st[0].ID != 0 {
		t.Fatalf("score tie should break on kills, got ID %d", st[0].ID)
	}
}

func TestStandingsSurvivalOutranksScore(t *testing.T) {
	// An eliminated ship never outranks one still flying, no matter how
	// many points it scored: running out of lives first is a loss.
	g := newTestMatch(ModeSingle, DifficultyEasy, 21)
	human, cpu := g.Ships[0], g.Ships[1]
	human.Score = 9999
	human.State = ShipEliminated
	human.ElimT = 12.5
	cpu.Score = 100 // CPU is still alive (ShipActive)
	if w := g.Winner(); w.ID != 1 {
		t.Fatalf("winner = ship %d, want the surviving rival (ship 1)", w.ID)
	}
	if st := g.Standings(); st[0].ID != 1 {
		t.Fatalf("standings leader = ship %d, want ship 1", st[0].ID)
	}
}

func TestStandingsEliminationOrder(t *testing.T) {
	// When everyone is eliminated, the ship that ran out of lives last wins
	// even on a lower score; identical elimination times fall back to score.
	g := newTestMatch(ModeTwoPlayer, DifficultyEasy, 22)
	p1, p2 := g.Ships[0], g.Ships[1]
	p1.State, p1.ElimT, p1.Score = ShipEliminated, 30, 500
	p2.State, p2.ElimT, p2.Score = ShipEliminated, 90, 100
	if w := g.Winner(); w.ID != 1 {
		t.Fatalf("winner = ship %d, want the later elimination (ship 1)", w.ID)
	}
	p1.ElimT = 90 // same tick as p2: score decides again
	if w := g.Winner(); w.ID != 0 {
		t.Fatalf("winner = ship %d, want the higher score (ship 0)", w.ID)
	}
}
