// Per-stage visual identity. This file intentionally carries no js/wasm
// build tag: the themes are pure data and pure functions, so they are
// unit-tested natively even though the renderer itself is wasm-only.
//
// Each stage (see game.Stage) cycles through a table of themes: a background
// clear color, a star tint, and two nebula tints. Themes are derived from
// the wave number the renderer already reads — the simulation is never
// touched, so determinism is unaffected.

package render

// stageTheme is one stage's backdrop identity. Every background stays dark
// (palette_test.go enforces the ceiling) so gameplay elements keep their
// contrast no matter which stage is being fought in.
type stageTheme struct {
	Name    string // human-readable label, for tests and logs
	BG      Color  // background clear color
	Star    Color  // tint applied to every star
	NebulaA Color  // first nebula tint
	NebulaB Color  // second nebula tint
}

// stageThemes is the identity table, cycled by stage number: stage 1 fights
// in Deep Space, stage 2 in Ember Reach, and so on, wrapping after the last
// entry. Stage 1 is deliberately the original look — the classic navy
// backdrop with cool white stars.
var stageThemes = []stageTheme{
	{
		Name:    "Deep Space",
		BG:      Color{0.012, 0.016, 0.050, 1}, // classic navy
		Star:    Color{0.85, 0.90, 1.00, 1},    // cool white-blue
		NebulaA: Color{0.30, 0.25, 0.75, 1},    // indigo
		NebulaB: Color{0.55, 0.20, 0.65, 1},    // violet
	},
	{
		Name:    "Ember Reach",
		BG:      Color{0.055, 0.018, 0.012, 1}, // dark ember
		Star:    Color{1.00, 0.85, 0.65, 1},    // warm amber
		NebulaA: Color{0.85, 0.30, 0.10, 1},    // ember orange
		NebulaB: Color{0.65, 0.12, 0.20, 1},    // burnt red
	},
	{
		Name:    "Viridian Deep",
		BG:      Color{0.010, 0.045, 0.038, 1}, // dark teal
		Star:    Color{0.70, 1.00, 0.85, 1},    // mint
		NebulaA: Color{0.10, 0.65, 0.45, 1},    // emerald
		NebulaB: Color{0.10, 0.45, 0.65, 1},    // sea blue
	},
	{
		Name:    "Violet Abyss",
		BG:      Color{0.040, 0.010, 0.055, 1}, // dark violet
		Star:    Color{0.90, 0.80, 1.00, 1},    // lavender
		NebulaA: Color{0.60, 0.15, 0.70, 1},    // magenta
		NebulaB: Color{0.30, 0.10, 0.60, 1},    // deep purple
	},
	{
		Name:    "Glacial Drift",
		BG:      Color{0.012, 0.038, 0.055, 1}, // dark ice blue
		Star:    Color{0.75, 0.95, 1.00, 1},    // ice white
		NebulaA: Color{0.15, 0.55, 0.75, 1},    // ice blue
		NebulaB: Color{0.45, 0.75, 0.85, 1},    // pale cyan
	},
}

// themeFor returns the backdrop identity for a 1-based stage number, cycling
// through the table. Stage numbers below 1 (before the first wave) fall back
// to the first theme.
func themeFor(stage int) stageTheme {
	if stage < 1 {
		stage = 1
	}
	return stageThemes[(stage-1)%len(stageThemes)]
}
