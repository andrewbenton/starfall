package render

import (
	"strings"
	"testing"

	"starfall/internal/game"
)

// allSprites returns every sprite the renderer can stamp, so the structural
// tests below cover the whole set exactly once.
func allSprites() []*Sprite {
	return []*Sprite{
		shipSprite, gruntSprite, weevilSprite, bossSprite, stageBossSprite,
		multiSprite, spreadSprite, missileSprite, speedSprite, lifeSprite,
	}
}

// TestSpriteRowsRectangular: every sprite is a perfect rectangle — a ragged
// row would smear the run encoding and stamp misaligned pixels.
func TestSpriteRowsRectangular(t *testing.T) {
	for _, s := range allSprites() {
		for y, row := range s.Rows {
			if len(row) != s.W {
				t.Errorf("%s: row %d has width %d, want %d (sprite W)", s.Name, y, len(row), s.W)
			}
		}
	}
}

// TestSpriteRolesValid: only '.' and the documented role characters may
// appear in art; anything else would encode to palette slot -1.
func TestSpriteRolesValid(t *testing.T) {
	for _, s := range allSprites() {
		for y, row := range s.Rows {
			for x := 0; x < len(row); x++ {
				ch := row[x]
				if ch != '.' && strings.IndexByte(roleChars, ch) < 0 {
					t.Errorf("%s: row %d col %d: invalid role char %q", s.Name, y, x, ch)
				}
			}
		}
	}
}

// TestSpriteMirrorSymmetric: the art is designed around a center column; a
// row that fails the mirror check is almost always a typo.
func TestSpriteMirrorSymmetric(t *testing.T) {
	for _, s := range allSprites() {
		for y, row := range s.Rows {
			for x := 0; x < len(row); x++ {
				m := len(row) - 1 - x
				if row[x] != row[m] {
					t.Errorf("%s: row %d not mirror-symmetric: col %d %q vs col %d %q",
						s.Name, y, x, row[x], m, row[m])
				}
			}
		}
	}
}

// TestSpriteNonEmpty: every sprite must actually draw something.
func TestSpriteNonEmpty(t *testing.T) {
	for _, s := range allSprites() {
		if len(s.runs) == 0 {
			t.Errorf("%s: sprite has no pixels", s.Name)
		}
	}
}

// TestSpriteRunsRoundTrip: the run encoding must reproduce the art exactly —
// same pixels, same roles, no gaps or overlaps.
func TestSpriteRunsRoundTrip(t *testing.T) {
	for _, s := range allSprites() {
		// Rebuild a role grid from the runs and compare to the source rows.
		grid := make([][]byte, s.H)
		for y := range grid {
			grid[y] = make([]byte, s.W)
			for x := range grid[y] {
				grid[y][x] = '.'
			}
		}
		for _, run := range s.runs {
			ch := roleChars[run.Role]
			for x := run.X0; x <= run.X1; x++ {
				if run.Row < 0 || run.Row >= s.H || x < 0 || x >= s.W {
					t.Fatalf("%s: run out of bounds: row %d x %d..%d", s.Name, run.Row, run.X0, run.X1)
				}
				if grid[run.Row][x] != '.' {
					t.Errorf("%s: run overlap at row %d col %d", s.Name, run.Row, x)
				}
				grid[run.Row][x] = ch
			}
		}
		for y := range grid {
			if string(grid[y]) != s.Rows[y] {
				t.Errorf("%s: row %d mismatch:\n got %q\nwant %q", s.Name, y, grid[y], s.Rows[y])
			}
		}
	}
}

// TestSpriteForType: each enemy class resolves to its own art, and the
// stage boss is the largest by pixel count (it is the largest target).
func TestSpriteForType(t *testing.T) {
	cases := []struct {
		typ  game.EnemyType
		want *Sprite
	}{
		{game.EnemyGrunt, gruntSprite},
		{game.EnemyWeevil, weevilSprite},
		{game.EnemyBoss, bossSprite},
		{game.EnemyStageBoss, stageBossSprite},
	}
	for _, tc := range cases {
		if got := spriteFor(tc.typ); got != tc.want {
			t.Errorf("spriteFor(%v) = %q, want %q", tc.typ, got.Name, tc.want.Name)
		}
	}
	if stageBossSprite.W*stageBossSprite.H <= bossSprite.W*bossSprite.H {
		t.Errorf("stage boss art (%dx%d) should be larger than boss art (%dx%d)",
			stageBossSprite.W, stageBossSprite.H, bossSprite.W, bossSprite.H)
	}
}

// TestPowerupSpriteForType: each powerup type resolves to its own art.
func TestPowerupSpriteForType(t *testing.T) {
	cases := []struct {
		typ  game.PowerupType
		want *Sprite
	}{
		{game.PowerMulti, multiSprite},
		{game.PowerSpread, spreadSprite},
		{game.PowerMissile, missileSprite},
		{game.PowerSpeed, speedSprite},
		{game.PowerLife, lifeSprite},
	}
	for _, tc := range cases {
		if got := powerupSpriteFor(tc.typ); got != tc.want {
			t.Errorf("powerupSpriteFor(%v) = %q, want %q", tc.typ, got.Name, tc.want.Name)
		}
	}
}

// TestSpriteFitsCollisionFootprint: sprites should roughly cover their
// collision circles so hits read as fair. Art pixels are stamped at 2 world
// units each, so the stamped width must be within a small margin of the
// entity's collision diameter.
func TestSpriteFitsCollisionFootprint(t *testing.T) {
	const px = spritePx // world units per art pixel; ties this check to the renderer's actual stamping scale
	cases := []struct {
		name   string
		s      *Sprite
		radius float64
	}{
		{"ship", shipSprite, game.ShipRadius},
		{"grunt", gruntSprite, game.EnemyRadius},
		{"weevil", weevilSprite, game.EnemyRadius},
		{"boss", bossSprite, game.EnemyRadius},
		{"stageboss", stageBossSprite, game.EnemyRadius * 1.8},
		{"multi", multiSprite, game.PowerupRadius},
		{"spread", spreadSprite, game.PowerupRadius},
		{"missile", missileSprite, game.PowerupRadius},
		{"speed", speedSprite, game.PowerupRadius},
		{"life", lifeSprite, game.PowerupRadius},
	}
	for _, tc := range cases {
		w := float64(tc.s.W) * px
		diam := tc.radius * 2
		// Allow the sprite to be up to ~25% narrower or wider than the hit
		// circle: pixel art is blocky, and some silhouettes are taller than
		// wide on purpose.
		if w < diam*0.7 || w > diam*1.3 {
			t.Errorf("%s: stamped width %.0f is too far from collision diameter %.0f", tc.name, w, diam)
		}
	}
}

// TestSpriteBudget: the heaviest realistic scene — the largest formation
// (8x4 = 32 enemies), a stage boss, the full starfield and its nebula
// backdrop, a screen-full of bullets, and both ships — must fit in one
// vertex batch. This is the guarantee that lets the renderer raise the
// budget for pixel art.
func TestSpriteBudget(t *testing.T) {
	const (
		maxEnemies  = 32  // waveSize caps formations at 8 cols x 4 rows
		maxStars    = 110 // render.NewStarfield(110) in cmd/web
		maxBullets  = 64
		maxShips    = 2
		maxPowerups = 16 // drops fall through in ~10s; 16 alive at once is a heavy-but-real scene
		flameQuads  = 1  // engine flame per ship
		starQuads   = 1  // one quad per star
		bulletQuads = 1  // one quad per bullet
		// Nebula backdrop (starfield.go): nebulaCount blobs, each nebulaLayers
		// nested quads faking a soft glow.
		nebBlobs    = 7
		nebLayers   = 3
		nebulaQuads = nebBlobs * nebLayers
	)
	// Worst case per enemy, in vertices. Each sprite run stamps to one quad,
	// and a quad is two triangles = six vertices, so VertexCount (runs *
	// floatsPerVertex) is already a vertex count. Stars, bullets, engine
	// flames, and nebula layers are single quads at the same six vertices.
	worstEnemy := 0
	for _, s := range []*Sprite{gruntSprite, weevilSprite, bossSprite} {
		if s.VertexCount() > worstEnemy {
			worstEnemy = s.VertexCount()
		}
	}
	worstPowerup := 0
	for _, s := range []*Sprite{multiSprite, spreadSprite, missileSprite, speedSprite, lifeSprite} {
		if s.VertexCount() > worstPowerup {
			worstPowerup = s.VertexCount()
		}
	}
	const quadVerts = 6                   // one quad = two triangles = six vertices
	totalVerts := maxEnemies*worstEnemy + // formation
		stageBossSprite.VertexCount() + // stage boss (boss waves hold it alone)
		maxStars*starQuads*quadVerts +
		nebulaQuads*quadVerts +
		maxBullets*bulletQuads*quadVerts +
		maxPowerups*worstPowerup +
		maxShips*(shipSprite.VertexCount()+flameQuads*quadVerts)
	if !spriteFits(totalVerts) {
		t.Errorf("worst-case scene needs %d vertices (> %d): enemy art too run-heavy",
			totalVerts, maxVertices)
	}
	t.Logf("worst-case scene: %d vertices of %d budget (formation worst %d verts/enemy, powerup worst %d)",
		totalVerts, maxVertices, worstEnemy, worstPowerup)
}

// brightness is the palette-ordering invariant: shade() lowers it and lift()
// raises it. Per-channel comparisons are wrong for colors that sit at a
// channel extreme (R=1 cannot lift higher in R; R=0 cannot shade lower), so
// the ordering is checked on total brightness instead.
func brightness(c Color) float32 { return c.R + c.G + c.B }

// TestShipSpritePalette: the ship palette derives every role from the
// pilot's identity color — body exact, light lifted, dark shaded, hottest.
func TestShipSpritePalette(t *testing.T) {
	s := &game.Ship{ID: 0}
	pal := shipSpritePalette(s, false)
	body := shipColor(s, false)
	if pal[palBody] != body {
		t.Errorf("palette body = %v, want ship color %v", pal[palBody], body)
	}
	if brightness(pal[palLight]) <= brightness(body) || brightness(pal[palDark]) >= brightness(body) {
		t.Errorf("palette shades not ordered around body: light %v dark %v body %v",
			pal[palLight], pal[palDark], body)
	}
	if brightness(pal[palHot]) <= brightness(pal[palLight]) {
		t.Errorf("hot (%v) should be lighter than light (%v)", pal[palHot], pal[palLight])
	}
}

// TestEnemySpritePalette: every enemy class gets a coherent palette in both
// color modes, with the same ordering invariant as the ship palette.
func TestEnemySpritePalette(t *testing.T) {
	types := []game.EnemyType{game.EnemyGrunt, game.EnemyWeevil, game.EnemyBoss, game.EnemyStageBoss}
	for _, typ := range types {
		for _, cb := range []bool{false, true} {
			e := &game.Enemy{Type: typ}
			pal := enemySpritePalette(e, cb)
			body := enemyColor(e, cb)
			if pal[palBody] != body {
				t.Errorf("%v cb=%v: palette body = %v, want %v", typ, cb, pal[palBody], body)
			}
			if brightness(pal[palDark]) >= brightness(pal[palBody]) || brightness(pal[palBody]) >= brightness(pal[palLight]) {
				t.Errorf("%v cb=%v: shades not ordered: dark %v body %v light %v",
					typ, cb, pal[palDark], pal[palBody], pal[palLight])
			}
		}
	}
}

// TestPowerupSpritePalette: every powerup type gets a coherent palette in
// both color modes, with the same ordering invariant as the ship palette.
func TestPowerupSpritePalette(t *testing.T) {
	types := []game.PowerupType{game.PowerMulti, game.PowerSpread, game.PowerMissile, game.PowerSpeed, game.PowerLife}
	for _, typ := range types {
		for _, cb := range []bool{false, true} {
			pal := powerupSpritePalette(typ, cb)
			body := powerupColor(typ, cb)
			if pal[palBody] != body {
				t.Errorf("%v cb=%v: palette body = %v, want %v", typ, cb, pal[palBody], body)
			}
			if brightness(pal[palDark]) >= brightness(pal[palBody]) || brightness(pal[palBody]) >= brightness(pal[palLight]) {
				t.Errorf("%v cb=%v: shades not ordered: dark %v body %v light %v",
					typ, cb, pal[palDark], pal[palBody], pal[palLight])
			}
		}
	}
}
