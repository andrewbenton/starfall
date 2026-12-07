package render

import (
	"testing"

	"starfall/internal/game"
)

// labelGame builds a minimal game for the label tests: the label logic only
// reads Mode, Ships, Score, Kills, and ID, none of which need a seeded sim.
func labelGame(mode game.Mode, ships ...*game.Ship) *game.Game {
	return &game.Game{Mode: mode, Ships: ships}
}

func TestShipLabelSinglePlayer(t *testing.T) {
	g := labelGame(game.ModeSingle,
		&game.Ship{ID: 0},
		&game.Ship{ID: 1, IsCPU: true})
	if got := ShipLabel(g, g.Ships[0]); got != "YOU" {
		t.Errorf("single-player ship 0 label = %q, want %q", got, "YOU")
	}
	if got := ShipLabel(g, g.Ships[1]); got != "OPPONENT" {
		t.Errorf("single-player ship 1 label = %q, want %q", got, "OPPONENT")
	}
	// The old ambiguous tags must not come back in single-player.
	for _, s := range g.Ships {
		if lbl := ShipLabel(g, s); lbl == "P1" || lbl == "CPU" {
			t.Errorf("single-player label %q is the ambiguous tag we replaced", lbl)
		}
	}
}

func TestShipLabelTwoPlayer(t *testing.T) {
	g := labelGame(game.ModeTwoPlayer,
		&game.Ship{ID: 0},
		&game.Ship{ID: 1})
	if got := ShipLabel(g, g.Ships[0]); got != "P1" {
		t.Errorf("two-player ship 0 label = %q, want %q", got, "P1")
	}
	if got := ShipLabel(g, g.Ships[1]); got != "P2" {
		t.Errorf("two-player ship 1 label = %q, want %q", got, "P2")
	}
}

func TestWinnerLineSinglePlayer(t *testing.T) {
	// Human wins: grammatical "YOU WIN!", not "YOU WINS!".
	g := labelGame(game.ModeSingle,
		&game.Ship{ID: 0, Score: 500, Kills: 4},
		&game.Ship{ID: 1, IsCPU: true, Score: 100, Kills: 1})
	if got := WinnerLine(g); got != "YOU WIN!" {
		t.Errorf("human-win banner = %q, want %q", got, "YOU WIN!")
	}
	// Opponent wins.
	g = labelGame(game.ModeSingle,
		&game.Ship{ID: 0, Score: 100, Kills: 1},
		&game.Ship{ID: 1, IsCPU: true, Score: 500, Kills: 4})
	if got := WinnerLine(g); got != "OPPONENT WINS!" {
		t.Errorf("opponent-win banner = %q, want %q", got, "OPPONENT WINS!")
	}
	// Level on score and kills: dead heat.
	g = labelGame(game.ModeSingle,
		&game.Ship{ID: 0, Score: 300, Kills: 2},
		&game.Ship{ID: 1, IsCPU: true, Score: 300, Kills: 2})
	if got := WinnerLine(g); got != "DEAD HEAT" {
		t.Errorf("tied banner = %q, want %q", got, "DEAD HEAT")
	}
	// Same score but different kills is not a dead heat; kills decide.
	g = labelGame(game.ModeSingle,
		&game.Ship{ID: 0, Score: 300, Kills: 1},
		&game.Ship{ID: 1, IsCPU: true, Score: 300, Kills: 2})
	if got := WinnerLine(g); got != "OPPONENT WINS!" {
		t.Errorf("kills-tiebreak banner = %q, want %q", got, "OPPONENT WINS!")
	}
}

func TestShipLabelSolo(t *testing.T) {
	// Solo holds one human ship; it is written from that pilot's view too.
	g := labelGame(game.ModeSolo, &game.Ship{ID: 0})
	if got := ShipLabel(g, g.Ships[0]); got != "YOU" {
		t.Errorf("solo label = %q, want %q", got, "YOU")
	}
}

func TestWinnerLineSolo(t *testing.T) {
	// No rival means nothing to declare over: solo shows no winner banner
	// even though the lone pilot tops the standings.
	g := labelGame(game.ModeSolo, &game.Ship{ID: 0, Score: 4200, Kills: 17})
	if got := WinnerLine(g); got != "" {
		t.Errorf("solo banner = %q, want empty (no rival)", got)
	}
}

func TestWinnerLineTwoPlayer(t *testing.T) {
	g := labelGame(game.ModeTwoPlayer,
		&game.Ship{ID: 0, Score: 500, Kills: 4},
		&game.Ship{ID: 1, Score: 100, Kills: 1})
	if got := WinnerLine(g); got != "P1 WINS!" {
		t.Errorf("P1-win banner = %q, want %q", got, "P1 WINS!")
	}
	g = labelGame(game.ModeTwoPlayer,
		&game.Ship{ID: 0, Score: 100, Kills: 1},
		&game.Ship{ID: 1, Score: 500, Kills: 4})
	if got := WinnerLine(g); got != "P2 WINS!" {
		t.Errorf("P2-win banner = %q, want %q", got, "P2 WINS!")
	}
	g = labelGame(game.ModeTwoPlayer,
		&game.Ship{ID: 0, Score: 300, Kills: 2},
		&game.Ship{ID: 1, Score: 300, Kills: 2})
	if got := WinnerLine(g); got != "DEAD HEAT" {
		t.Errorf("tied banner = %q, want %q", got, "DEAD HEAT")
	}
}

// TestWinnerLineSurvivalBeatsScore covers the false-win bug: the match only
// ends when the human runs out of lives, so a human who died first must
// never win on score alone.
func TestWinnerLineSurvivalBeatsScore(t *testing.T) {
	// Human eliminated with a huge lead, rival still flying: rival wins.
	g := labelGame(game.ModeSingle,
		&game.Ship{ID: 0, State: game.ShipEliminated, ElimT: 12, Score: 5000, Kills: 20},
		&game.Ship{ID: 1, IsCPU: true, Score: 100, Kills: 1})
	if got := WinnerLine(g); got != "OPPONENT WINS!" {
		t.Errorf("banner = %q, want %q (survival outranks score)", got, "OPPONENT WINS!")
	}

	// Everyone eliminated: the pilot who outlived the other wins, even on a
	// lower score.
	g = labelGame(game.ModeSingle,
		&game.Ship{ID: 0, State: game.ShipEliminated, ElimT: 90, Score: 100, Kills: 1},
		&game.Ship{ID: 1, IsCPU: true, State: game.ShipEliminated, ElimT: 30, Score: 5000, Kills: 20})
	if got := WinnerLine(g); got != "YOU WIN!" {
		t.Errorf("banner = %q, want %q (outlived the rival)", got, "YOU WIN!")
	}

	// Same fate, eliminated at the same moment, level on score and kills:
	// dead heat.
	g = labelGame(game.ModeSingle,
		&game.Ship{ID: 0, State: game.ShipEliminated, ElimT: 40, Score: 300, Kills: 2},
		&game.Ship{ID: 1, IsCPU: true, State: game.ShipEliminated, ElimT: 40, Score: 300, Kills: 2})
	if got := WinnerLine(g); got != "DEAD HEAT" {
		t.Errorf("banner = %q, want %q", got, "DEAD HEAT")
	}

	// Level on score and kills but eliminated at different moments: not a
	// dead heat — the later elimination wins.
	g = labelGame(game.ModeSingle,
		&game.Ship{ID: 0, State: game.ShipEliminated, ElimT: 40, Score: 300, Kills: 2},
		&game.Ship{ID: 1, IsCPU: true, State: game.ShipEliminated, ElimT: 80, Score: 300, Kills: 2})
	if got := WinnerLine(g); got != "OPPONENT WINS!" {
		t.Errorf("banner = %q, want %q", got, "OPPONENT WINS!")
	}
}

func TestWinnerLineTwoPlayerEliminationOrder(t *testing.T) {
	// P1 died first despite the higher score: P2 outlived them and wins.
	g := labelGame(game.ModeTwoPlayer,
		&game.Ship{ID: 0, State: game.ShipEliminated, ElimT: 30, Score: 500, Kills: 4},
		&game.Ship{ID: 1, State: game.ShipEliminated, ElimT: 90, Score: 100, Kills: 1})
	if got := WinnerLine(g); got != "P2 WINS!" {
		t.Errorf("banner = %q, want %q", got, "P2 WINS!")
	}
}
