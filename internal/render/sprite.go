// Code-defined pixel-art sprites. Like palette.go, this file intentionally
// carries no js/wasm build tag: the sprite data, the run-length encoding,
// and the palette resolution are pure, so they are unit-tested natively
// even though the renderer itself is wasm-only.
//
// A sprite is a rectangle of role characters, one per art pixel. Each role
// resolves to a palette color at draw time, so the same art serves every
// pilot identity and both palettes (normal and colorblind):
//
//	'.'  transparent
//	'b'  body    the entity's primary color
//	'l'  light   highlight/trim, the body lifted toward white
//	'd'  dark    shading/outline, the body shaded toward black
//	'h'  hot     bright accent: canopy, eyes, engine core
//
// The renderer stamps each horizontal run of same-role pixels as one quad
// (see render.go), so the vertex cost scales with runs, not pixels.
//
// The sprite art itself (shipSprite, gruntSprite, weevilSprite, bossSprite,
// stageBossSprite, multiSprite, spreadSprite, missileSprite, speedSprite,
// lifeSprite) lives in sprites_gen.go, which is generated and validated
// by gen_sprites.py — rebuild it with:
//
//	python3 internal/render/gen_sprites.py

package render

import (
	"strings"

	"starfall/internal/game"
)

// roleChars lists the valid role characters; a character's position in the
// string is its palette slot index.
const roleChars = "blhd"

const (
	palBody  = 0 // 'b'
	palLight = 1 // 'l'
	palDark  = 2 // 'd'
	palHot   = 3 // 'h'
)

// spritePx is the world size of one art pixel. The renderer stamps sprites at
// this scale and the collision-footprint test checks against the same value,
// so art and hitbox cannot drift apart.
const spritePx = 2.0

// spritePalette holds the four resolved colors a sprite draws with.
type spritePalette [4]Color

// Run is a horizontal run of same-role pixels: one quad when stamped.
// X0 and X1 are inclusive column indices.
type Run struct {
	Row, X0, X1 int
	Role        int // index into spritePalette
}

// Sprite is pixel art defined as rows of role characters. Rows must all be
// the same width; invalid data is caught by sprite_test.go, not at runtime.
type Sprite struct {
	Name string
	Rows []string
	W, H int
	runs []Run
}

// newSprite builds a sprite from its art rows and precomputes the run
// encoding used for drawing.
func newSprite(name string, rows []string) *Sprite {
	s := &Sprite{Name: name, Rows: rows}
	if len(rows) > 0 {
		s.W = len(rows[0])
	}
	s.H = len(rows)
	for y, row := range rows {
		for x := 0; x < len(row); {
			ch := row[x]
			if ch == '.' {
				x++
				continue
			}
			x0 := x
			for x < len(row) && row[x] == ch {
				x++
			}
			s.runs = append(s.runs, Run{
				Row:  y,
				X0:   x0,
				X1:   x - 1,
				Role: strings.IndexByte(roleChars, ch),
			})
		}
	}
	return s
}

// VertexCount is the number of vertices needed to stamp this sprite: one
// quad per run, and a quad is two triangles = six vertices.
func (s *Sprite) VertexCount() int { return len(s.runs) * floatsPerVertex }

// spriteFor returns the art for an enemy type.
func spriteFor(t game.EnemyType) *Sprite {
	switch t {
	case game.EnemyStageBoss:
		return stageBossSprite
	case game.EnemyBoss:
		return bossSprite
	case game.EnemyWeevil:
		return weevilSprite
	default:
		return gruntSprite
	}
}

// powerupSpriteFor returns the art for a powerup type.
func powerupSpriteFor(t game.PowerupType) *Sprite {
	switch t {
	case game.PowerSpread:
		return spreadSprite
	case game.PowerMissile:
		return missileSprite
	case game.PowerSpeed:
		return speedSprite
	case game.PowerLife:
		return lifeSprite
	default:
		return multiSprite
	}
}

// shade darkens a color by multiplying its channels (alpha preserved).
func shade(c Color, f float32) Color {
	return Color{R: c.R * f, G: c.G * f, B: c.B * f, A: c.A}
}

// lift raises each channel toward white by a fraction of its remaining
// range, so highlights stay within the hue's family.
func lift(c Color, f float32) Color {
	return Color{
		R: c.R + (1-c.R)*f,
		G: c.G + (1-c.G)*f,
		B: c.B + (1-c.B)*f,
		A: c.A,
	}
}

// withAlpha scales a color's alpha (used for the invulnerability blink).
func withAlpha(c Color, a float32) Color {
	c.A = a
	return c
}

// shipSpritePalette resolves the ship's art roles: the hull takes the
// pilot's identity color, and the shades derive from it so the sprite reads
// as one material under both palettes.
func shipSpritePalette(s *game.Ship, cb bool) spritePalette {
	body := shipColor(s, cb)
	return spritePalette{
		palBody:  body,
		palLight: lift(body, 0.55),
		palDark:  shade(body, 0.50),
		palHot:   lift(body, 0.88),
	}
}

// enemySpritePalette resolves an enemy's art roles from its class color.
func enemySpritePalette(e *game.Enemy, cb bool) spritePalette {
	body := enemyColor(e, cb)
	return spritePalette{
		palBody:  body,
		palLight: lift(body, 0.50),
		palDark:  shade(body, 0.45),
		palHot:   lift(body, 0.85),
	}
}

// powerupSpritePalette resolves a powerup's art roles from its type color.
func powerupSpritePalette(t game.PowerupType, cb bool) spritePalette {
	body := powerupColor(t, cb)
	return spritePalette{
		palBody:  body,
		palLight: lift(body, 0.55),
		palDark:  shade(body, 0.45),
		palHot:   lift(body, 0.90),
	}
}
