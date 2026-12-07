// This file is deliberately free of build tags so the pilot-facing label
// logic can be unit-tested natively (like button.go), even though the HUD
// that draws it lives in js/wasm-only code.

package render

import (
	"fmt"

	"starfall/internal/game"
)

// ShipLabel names a ship in the playfield HUD and the game-over standings.
// Modes with a rival — single-player vs the CPU — are written from the human
// pilot's point of view ("YOU" and "OPPONENT") because "P1"/"CPU" read as
// ambiguous player tags; two-player keeps the neutral P1/P2. In every mode
// with a rival, ship 0 is the human and ship 1 the CPU, so the ID alone
// decides the name. Solo matches hold one ship, always labeled "YOU".
func ShipLabel(g *game.Game, s *game.Ship) string {
	if g.Mode == game.ModeTwoPlayer {
		return fmt.Sprintf("P%d", s.ID+1)
	}
	if s.ID == 0 {
		return "YOU"
	}
	return "OPPONENT"
}

// WinnerLine returns the banner drawn under the game-over standings: the
// winner's label with correct grammar ("YOU WIN!", not "YOU WINS!"), or
// "DEAD HEAT" when the two ships are indistinguishable in the standings —
// same fate (both alive or both eliminated), eliminated at the same moment,
// and level on both score and kills. Solo has no rival to declare over, so
// it returns the empty string and the HUD skips the banner.
func WinnerLine(g *game.Game) string {
	if g.Mode == game.ModeSolo {
		return ""
	}
	st := g.Standings()
	if len(st) == 2 && sameFate(st[0], st[1]) {
		return "DEAD HEAT"
	}
	w := st[0]
	if g.Mode != game.ModeTwoPlayer && w.ID == 0 {
		return "YOU WIN!"
	}
	return ShipLabel(g, w) + " WINS!"
}

// sameFate reports whether two ships are tied on every standings criterion,
// so neither outlived nor outscored the other.
func sameFate(a, b *game.Ship) bool {
	return a.State == b.State && a.ElimT == b.ElimT &&
		a.Score == b.Score && a.Kills == b.Kills
}
