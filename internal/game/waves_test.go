package game

import "testing"

// TestStageMapping pins the wave→stage derivation used by the renderer's
// per-stage identity: waves 1..StageWaves belong to stage 1, and every
// following block of StageWaves waves is the next stage. Wave numbers below
// 1 (before the first wave) report stage 1.
func TestStageMapping(t *testing.T) {
	cases := []struct{ wave, want int }{
		{-3, 1}, {0, 1}, {1, 1}, {4, 1}, {5, 1},
		{6, 2}, {9, 2}, {10, 2},
		{11, 3}, {15, 3},
		{21, 5}, {25, 5}, {26, 6},
	}
	for _, tc := range cases {
		if got := Stage(tc.wave); got != tc.want {
			t.Errorf("Stage(%d) = %d, want %d", tc.wave, got, tc.want)
		}
	}
	// The stage advances exactly one step on the wave right after each
	// boss-wave finale, and never otherwise.
	for wave := 2; wave <= 40; wave++ {
		advance := (wave-1)%StageWaves == 0
		got, prev := Stage(wave), Stage(wave-1)
		if advance && got != prev+1 {
			t.Errorf("Stage(%d) = %d, want %d (stage must advance after boss wave %d)",
				wave, got, prev+1, wave-1)
		}
		if !advance && got != prev {
			t.Errorf("Stage(%d) = %d, want %d (mid-stage waves must not change stage)",
				wave, got, prev)
		}
	}
}

// TestStageCycle pins the stage structure: regular waves are full
// formations led by a marching row of boss-class enemies, and every
// StageWaves-th wave is the stage finale — the singular stage boss appears
// alone, with durability far above a single hit.
func TestStageCycle(t *testing.T) {
	g := NewGame(7)
	g.startMatch(ModeTwoPlayer)
	if g.Wave != 1 {
		t.Fatalf("startMatch should begin at wave 1, got %d", g.Wave)
	}
	for wave := 1; wave <= 2*StageWaves; wave++ {
		if wave > 1 {
			g.startWave()
			if g.Wave != wave {
				t.Fatalf("startWave advanced to %d, want %d", g.Wave, wave)
			}
		}
		if IsBossWave(wave) {
			stageBosses := enemiesOfType(g, EnemyStageBoss)
			if len(stageBosses) != 1 {
				t.Errorf("boss wave %d: %d stage bosses, want exactly 1", wave, len(stageBosses))
			} else {
				b := stageBosses[0]
				if b.MaxHP <= 1 || b.HP != b.MaxHP {
					t.Errorf("boss wave %d: boss HP %d/%d, want full durability > 1", wave, b.HP, b.MaxHP)
				}
				if b.State != EnemyHovering {
					t.Errorf("boss wave %d: boss state %v, want EnemyHovering", wave, b.State)
				}
			}
			if len(g.Enemies) != 1 {
				t.Errorf("boss wave %d: %d enemies total, want the boss alone", wave, len(g.Enemies))
			}
			for _, typ := range []EnemyType{EnemyGrunt, EnemyWeevil, EnemyBoss} {
				if n := len(enemiesOfType(g, typ)); n != 0 {
					t.Errorf("boss wave %d: %d enemies of type %v, want none alongside the stage boss", wave, n, typ)
				}
			}
		} else {
			if n := len(enemiesOfType(g, EnemyStageBoss)); n != 0 {
				t.Errorf("regular wave %d: %d stage bosses, want none", wave, n)
			}
			if n := len(enemiesOfType(g, EnemyBoss)); n < g.formationCols {
				t.Errorf("regular wave %d: %d boss-class enemies, want a full front row of %d", wave, n, g.formationCols)
			}
			if len(enemiesOfType(g, EnemyWeevil)) == 0 {
				t.Errorf("regular wave %d: no weevils in the formation", wave)
			}
			for _, e := range g.Enemies {
				if e.MaxHP != 1 || e.HP != 1 {
					t.Errorf("regular wave %d: formation enemy has HP %d/%d, want 1/1", wave, e.HP, e.MaxHP)
				}
			}
		}
	}
}
