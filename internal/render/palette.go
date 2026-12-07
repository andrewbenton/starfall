// Palette and color rules. This file intentionally carries no js/wasm build
// tag: the colors are pure data and pure functions, so they are unit-tested
// natively even though the renderer itself is wasm-only.

package render

import "starfall/internal/game"

// Color is a vertex color; channels are in [0,1].
type Color struct{ R, G, B, A float32 }

// Scene palette. Each pilot owns one hue: the ship, the pilot's bullets,
// and the pilot's HUD elements all share it, so shots and interface pieces
// read as one identity.
var (
	colShipP1    = Color{0.35, 0.90, 1.00, 1} // P1 hull: cyan
	colShipP2    = Color{1.00, 0.65, 0.25, 1} // P2 hull: orange
	colShipCPU   = Color{0.78, 0.52, 1.00, 1} // CPU hull: purple
	colFlame     = Color{1.00, 0.80, 0.30, 0.9}
	colEBullet   = Color{1.00, 0.45, 0.30, 1} // enemy fire: danger red-orange
	colGrunt     = Color{0.35, 0.85, 1.00, 1}
	colWeevil    = Color{1.00, 0.85, 0.35, 1}
	colBoss      = Color{1.00, 0.40, 0.60, 1}
	colStageBoss = Color{0.78, 0.12, 0.22, 1} // stage finale boss: deep crimson
)

// Colorblind-safe gameplay palette (Okabe–Ito anchors). When the colorblind
// option is on, these replace the scene palette for every gameplay element —
// ships, bullets, enemies, enemy fire — with hues and lightness chosen to
// stay separable under protan, deutan, and tritan vision (verified by
// palette_test.go). The starfield, background, and interface text keep
// their colors.
var (
	cbShipP1  = Color{0.337, 0.706, 0.914, 1} // sky blue       #56B4E9
	cbShipP2  = Color{0.000, 0.620, 0.451, 1} // bluish green   #009E73
	cbShipCPU = Color{0.800, 0.475, 0.655, 1} // reddish purple #CC79A7
	cbEBullet = Color{0.835, 0.369, 0.000, 1} // vermillion     #D55E00
	cbGrunt   = Color{0.902, 0.624, 0.000, 1} // orange         #E69F00
	cbWeevil  = Color{0.941, 0.894, 0.259, 1} // yellow         #F0E442
	cbBoss    = Color{0.000, 0.447, 0.698, 1} // blue           #0072B2
	// The stage boss goes near-white: achromatic, so it stays luminance-
	// distinct from every other anchor under all three simulated deficiencies.
	cbStageBoss = Color{0.960, 0.960, 0.980, 1}
)

var (
	colMulti   = Color{0.25, 0.90, 0.50, 1} // multi-shot: green
	colSpread  = Color{0.45, 0.82, 1.00, 1} // spread shot: sky
	colMissile = Color{1.00, 0.50, 0.85, 1} // homing missile: pink
	colSpeed   = Color{0.92, 0.92, 0.96, 1} // ship speed: silver
	colLife    = Color{1.00, 0.85, 0.35, 1} // extra life: gold
)

// Colorblind-safe powerup hues: the same Okabe–Ito anchors the scene uses
// for ships and the weevil. Powerups are small icons with unmistakable
// silhouettes, so reusing anchors keeps the palette tight; the test suite
// verifies they stay separable from enemy fire under all three deficiencies.
var (
	cbMulti   = Color{0.000, 0.620, 0.451, 1} // bluish green   #009E73
	cbSpread  = Color{0.337, 0.706, 0.914, 1} // sky blue       #56B4E9
	cbMissile = Color{0.800, 0.475, 0.655, 1} // reddish purple #CC79A7
	// Speed goes light grey: mid greys collide with the protan-simulated
	// missile pink and spread sky, and near-white belongs to the stage boss.
	cbSpeed = Color{0.850, 0.850, 0.880, 1}
	cbLife  = Color{0.941, 0.894, 0.259, 1} // yellow         #F0E442
)

// bulletWhiten is how far a bullet color is lifted toward white from its
// ship's hue: same pilot, high contrast against the night sky.
const bulletWhiten = 0.45

// shipColor returns the identity color of a ship. cb selects the
// colorblind-safe palette.
func shipColor(s *game.Ship, cb bool) Color {
	if cb {
		switch {
		case s.IsCPU:
			return cbShipCPU
		case s.ID == 1:
			return cbShipP2
		default:
			return cbShipP1
		}
	}
	switch {
	case s.IsCPU:
		return colShipCPU
	case s.ID == 1:
		return colShipP2
	default:
		return colShipP1
	}
}

// bulletColor returns a brighter variant of the ship's hue, so a pilot's
// shots visually belong to them — and to their HUD color. In colorblind mode
// shots keep the pilot's exact hue instead: whitening would wash out the
// very differences the safe palette exists to preserve.
func bulletColor(s *game.Ship, cb bool) Color {
	if cb {
		return shipColor(s, true)
	}
	c := shipColor(s, false)
	return Color{R: whiten(c.R), G: whiten(c.G), B: whiten(c.B), A: 1}
}

// enemyColor returns the body color of an enemy.
func enemyColor(e *game.Enemy, cb bool) Color {
	if cb {
		switch e.Type {
		case game.EnemyStageBoss:
			return cbStageBoss
		case game.EnemyBoss:
			return cbBoss
		case game.EnemyWeevil:
			return cbWeevil
		default:
			return cbGrunt
		}
	}
	switch e.Type {
	case game.EnemyStageBoss:
		return colStageBoss
	case game.EnemyBoss:
		return colBoss
	case game.EnemyWeevil:
		return colWeevil
	default:
		return colGrunt
	}
}

// enemyBulletColor returns the color of enemy fire.
func enemyBulletColor(cb bool) Color {
	if cb {
		return cbEBullet
	}
	return colEBullet
}

// powerupColor returns the hue of a powerup type. cb selects the
// colorblind-safe palette.
func powerupColor(t game.PowerupType, cb bool) Color {
	if cb {
		switch t {
		case game.PowerSpread:
			return cbSpread
		case game.PowerMissile:
			return cbMissile
		case game.PowerSpeed:
			return cbSpeed
		case game.PowerLife:
			return cbLife
		default:
			return cbMulti
		}
	}
	switch t {
	case game.PowerSpread:
		return colSpread
	case game.PowerMissile:
		return colMissile
	case game.PowerSpeed:
		return colSpeed
	case game.PowerLife:
		return colLife
	default:
		return colMulti
	}
}

// whiten lifts one channel toward 1 by a fraction of its remaining range.
func whiten(v float32) float32 { return v + (1-v)*bulletWhiten }

// shipByID finds a ship by ID, or nil if there is none.
func shipByID(g *game.Game, id int) *game.Ship {
	for i := range g.Ships {
		if g.Ships[i].ID == id {
			return g.Ships[i]
		}
	}
	return nil
}
