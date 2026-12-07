package render

import (
	"math"
	"testing"

	"starfall/internal/game"
)

// The three pilots of a match: human P1, human P2, and the CPU rival. The
// CPU shares ID 1 with P2 but is a different identity (single-player).
func pilots() map[string]*game.Ship {
	return map[string]*game.Ship{
		"p1":  {ID: 0},
		"p2":  {ID: 1},
		"cpu": {ID: 1, IsCPU: true},
	}
}

func colorDist(a, b Color) float64 {
	dr := float64(a.R) - float64(b.R)
	dg := float64(a.G) - float64(b.G)
	db := float64(a.B) - float64(b.B)
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

func TestShipColorPerPilot(t *testing.T) {
	p := pilots()
	cases := []struct {
		name string
		s    *game.Ship
		want Color
	}{
		{"p1", p["p1"], colShipP1},
		{"p2", p["p2"], colShipP2},
		{"cpu", p["cpu"], colShipCPU},
	}
	for _, tc := range cases {
		if got := shipColor(tc.s, false); got != tc.want {
			t.Errorf("shipColor(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestShipColorsDistinct(t *testing.T) {
	p := pilots()
	names := []string{"p1", "p2", "cpu"}
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			d := colorDist(shipColor(p[names[i]], false), shipColor(p[names[j]], false))
			if d < 0.3 {
				t.Errorf("ship colors %s vs %s too close (d=%.3f)", names[i], names[j], d)
			}
		}
	}
}

// TestBulletColorIsWhitenedShipHue pins the "bullets match their ship"
// rule: every bullet channel is the ship channel lifted toward white by
// exactly bulletWhiten of the remaining range (and never darker).
func TestBulletColorIsWhitenedShipHue(t *testing.T) {
	for name, s := range pilots() {
		ship, bullet := shipColor(s, false), bulletColor(s, false)
		if bullet.A != 1 {
			t.Errorf("%s bullet alpha = %v, want 1", name, bullet.A)
		}
		sc := []float32{ship.R, ship.G, ship.B}
		bc := []float32{bullet.R, bullet.G, bullet.B}
		for ch := 0; ch < 3; ch++ {
			if bc[ch] < sc[ch] {
				t.Errorf("%s bullet channel %d darker than ship (%v < %v)", name, ch, bc[ch], sc[ch])
			}
			if sc[ch] >= 1 {
				if bc[ch] != 1 {
					t.Errorf("%s: saturated ship channel %d should stay 1, got %v", name, ch, bc[ch])
				}
				continue
			}
			got := (float64(bc[ch]) - float64(sc[ch])) / (1 - float64(sc[ch]))
			if math.Abs(got-bulletWhiten) > 1e-5 {
				t.Errorf("%s channel %d lift = %.5f, want %.5f", name, ch, got, bulletWhiten)
			}
		}
	}
}

// TestBulletColorsPairwiseDistinct is the regression guard for the original
// complaint: CPU bullets used to be the same color as player bullets. Every
// shot color in the game — P1, P2, CPU, and enemy fire — must stay clearly
// separated in RGB space.
func TestBulletColorsPairwiseDistinct(t *testing.T) {
	p := pilots()
	colors := map[string]Color{
		"p1":    bulletColor(p["p1"], false),
		"p2":    bulletColor(p["p2"], false),
		"cpu":   bulletColor(p["cpu"], false),
		"enemy": colEBullet,
	}
	names := []string{"p1", "p2", "cpu", "enemy"}
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			d := colorDist(colors[names[i]], colors[names[j]])
			if d < 0.25 {
				t.Errorf("bullet colors %s vs %s too close (d=%.3f)", names[i], names[j], d)
			}
		}
	}
}

// TestPowerupColorsDistinct: the powerup hues must be tellable apart at a
// glance in the normal palette — a player picking a stack up should know
// what they are grabbing before the icon lands.
func TestPowerupColorsDistinct(t *testing.T) {
	types := []game.PowerupType{game.PowerMulti, game.PowerSpread, game.PowerMissile, game.PowerSpeed, game.PowerLife}
	for i := range types {
		for j := i + 1; j < len(types); j++ {
			d := colorDist(powerupColor(types[i], false), powerupColor(types[j], false))
			if d < 0.25 {
				t.Errorf("powerup colors %v vs %v too close (d=%.3f)", types[i], types[j], d)
			}
		}
	}
}

// --- Colorblind-safe palette ---------------------------------------------

// cvdMatrices are standard dichromat-approximation matrices applied to sRGB
// channels (Brettel/Viénot style). They are a test instrument only: the game
// never simulates color blindness, it ships a palette that survives it.
var cvdMatrices = map[string][3][3]float64{
	"protanopia": {
		{0.152286, 1.052583, -0.204868},
		{0.114503, 0.786281, 0.099216},
		{-0.003882, -0.048116, 1.051998},
	},
	"deuteranopia": {
		{0.367322, 0.860646, -0.227968},
		{0.280085, 0.672501, 0.047413},
		{-0.011820, 0.042940, 0.968881},
	},
	"tritanopia": {
		{1.255528, -0.076749, -0.178779},
		{-0.078411, 0.930809, 0.147602},
		{0.004733, 0.691367, 0.303900},
	},
}

// simulateCVD applies one dichromat-approximation matrix, clamping to range.
func simulateCVD(c Color, m [3][3]float64) Color {
	cl := func(v float64) float32 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return float32(v)
	}
	r, g, b := float64(c.R), float64(c.G), float64(c.B)
	return Color{
		R: cl(m[0][0]*r + m[0][1]*g + m[0][2]*b),
		G: cl(m[1][0]*r + m[1][1]*g + m[1][2]*b),
		B: cl(m[2][0]*r + m[2][1]*g + m[2][2]*b),
		A: c.A,
	}
}

// TestColorblindBulletsMatchHue pins the colorblind-mode rule: whitening a
// bullet would wash out the hue differences the safe palette exists to
// preserve, so shots keep their pilot's exact hue.
func TestColorblindBulletsMatchHue(t *testing.T) {
	p := pilots()
	for name, s := range p {
		if bulletColor(s, true) != shipColor(s, true) {
			t.Errorf("%s: colorblind bullet should keep the exact ship hue", name)
		}
	}
}

// TestColorblindPaletteSurvivesCVD is the regression guard for the
// accessibility mode: within each gameplay group — pilot identities plus
// enemy fire, and enemy types plus enemy fire — every pair of colors must
// stay clearly separable under simulated protan, deutan, and tritan vision.
func TestColorblindPaletteSurvivesCVD(t *testing.T) {
	p := pilots()
	type swatch struct {
		name string
		c    Color
	}
	groups := []struct {
		name     string
		swatches []swatch
	}{
		{
			"pilots vs enemy fire",
			[]swatch{
				{"p1", shipColor(p["p1"], true)},
				{"p2", shipColor(p["p2"], true)},
				{"cpu", shipColor(p["cpu"], true)},
				{"enemy fire", enemyBulletColor(true)},
			},
		},
		{
			"enemy types vs enemy fire",
			[]swatch{
				{"grunt", enemyColor(&game.Enemy{Type: game.EnemyGrunt}, true)},
				{"weevil", enemyColor(&game.Enemy{Type: game.EnemyWeevil}, true)},
				{"boss", enemyColor(&game.Enemy{Type: game.EnemyBoss}, true)},
				{"stage boss", enemyColor(&game.Enemy{Type: game.EnemyStageBoss}, true)},
				{"enemy fire", enemyBulletColor(true)},
			},
		},
		{
			// Powerups reuse ship/weevil anchors on purpose (their silhouettes
			// carry the identity; speed takes neutral grey), so the guarantee
			// here is that no powerup is ever confused with enemy fire.
			"power-up types vs enemy fire",
			[]swatch{
				{"multi", powerupColor(game.PowerMulti, true)},
				{"spread", powerupColor(game.PowerSpread, true)},
				{"missile", powerupColor(game.PowerMissile, true)},
				{"speed", powerupColor(game.PowerSpeed, true)},
				{"life", powerupColor(game.PowerLife, true)},
				{"enemy fire", enemyBulletColor(true)},
			},
		},
	}
	const minDist = 0.20
	for _, grp := range groups {
		for sim, m := range cvdMatrices {
			for i := range grp.swatches {
				for j := i + 1; j < len(grp.swatches); j++ {
					a := simulateCVD(grp.swatches[i].c, m)
					b := simulateCVD(grp.swatches[j].c, m)
					if d := colorDist(a, b); d < minDist {
						t.Errorf("%s under %s: %s vs %s too close (d=%.3f)",
							grp.name, sim, grp.swatches[i].name, grp.swatches[j].name, d)
					}
				}
			}
		}
	}
}
