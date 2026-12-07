package render

import "testing"

// TestThemeForCycles: the identity table wraps with the stage number —
// stage 1 gets the first theme, stage n+len gets the first theme again.
// Stages below 1 (before the first wave) fall back to the first theme.
func TestThemeForCycles(t *testing.T) {
	n := len(stageThemes)
	if n == 0 {
		t.Fatal("stageThemes is empty")
	}
	for stage := 1; stage <= 3*n+2; stage++ {
		want := stageThemes[(stage-1)%n]
		if got := themeFor(stage); got != want {
			t.Errorf("themeFor(%d) = %s, want %s", stage, got.Name, want.Name)
		}
	}
	for _, stage := range []int{0, -1, -7} {
		if got := themeFor(stage); got != stageThemes[0] {
			t.Errorf("themeFor(%d) = %s, want fallback %s", stage, got.Name, stageThemes[0].Name)
		}
	}
}

// TestStageOneIsTheClassicLook guards the original deep-space backdrop:
// stage 1 must keep the exact clear color the menu (wave 0) and the e2e
// pixel tests sample.
func TestStageOneIsTheClassicLook(t *testing.T) {
	th := themeFor(1)
	want := Color{0.012, 0.016, 0.050, 1}
	if th.BG != want {
		t.Errorf("stage 1 background = %+v, want %+v (classic look changed)", th.BG, want)
	}
}

// TestThemeChannelsValid: every theme channel is a proper opaque color in
// [0,1]; anything else would render as garbage or clamp unpredictably.
func TestThemeChannelsValid(t *testing.T) {
	for _, th := range stageThemes {
		for _, c := range []Color{th.BG, th.Star, th.NebulaA, th.NebulaB} {
			for _, ch := range []float32{c.R, c.G, c.B, c.A} {
				if ch < 0 || ch > 1 {
					t.Errorf("theme %s: channel out of range: %+v", th.Name, c)
				}
			}
			if c.A != 1 {
				t.Errorf("theme %s: color must be opaque, got alpha %v (%+v)", th.Name, c.A, c)
			}
		}
	}
}

// TestThemeBackgroundsDark: every background must stay dark so ships,
// bullets, and enemies keep their contrast in every stage. The ceilings are
// generous enough for a tinted night sky but reject a washed-out backdrop.
func TestThemeBackgroundsDark(t *testing.T) {
	const maxChannel, maxSum = 0.06, 0.16
	for _, th := range stageThemes {
		c := th.BG
		if c.R > maxChannel || c.G > maxChannel || c.B > maxChannel {
			t.Errorf("theme %s: background channel too bright: %+v", th.Name, c)
		}
		if sum := c.R + c.G + c.B; sum > maxSum {
			t.Errorf("theme %s: background sum %v too bright (max %v): %+v",
				th.Name, sum, maxSum, c)
		}
	}
}

// TestThemesDistinct: no two stages may share a backdrop identity. The check
// spans the whole identity vector (background, star tint, both nebula tints)
// so stages can differ in hue family even when two backgrounds sit at a
// similar luminance.
func TestThemesDistinct(t *testing.T) {
	const minDistance = 0.5 // L1 over the 12-channel identity vector
	for i := range stageThemes {
		for j := i + 1; j < len(stageThemes); j++ {
			a, b := stageThemes[i], stageThemes[j]
			var d float32
			for _, pair := range [][2]Color{
				{a.BG, b.BG}, {a.Star, b.Star},
				{a.NebulaA, b.NebulaA}, {a.NebulaB, b.NebulaB},
			} {
				d += absF(pair[0].R-pair[1].R) + absF(pair[0].G-pair[1].G) +
					absF(pair[0].B-pair[1].B)
			}
			if d < minDistance {
				t.Errorf("themes %s and %s are too similar (distance %.3f < %.3f)",
					a.Name, b.Name, d, minDistance)
			}
		}
	}
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
