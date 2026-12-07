package game

// enemyAggression scales how relentlessly the enemy formation attacks. It is
// the "board pressure" half of difficulty. Every tier currently runs the
// neutral profile — see aggressionFor for the measured reason board scaling
// was shelved — but the mechanism stays wired so it can be revisited.
//
// Every field is a multiplier on an existing baseline constant, and each is
// applied at the point where the baseline RNG draw happens. That keeps RNG
// consumption identical across tiers, so a fixed seed still produces a
// deterministic match — only the *magnitude* of the enemy pressure changes.
type enemyAggression struct {
	diveIntervalMul float64 // >1 = longer gaps between dives (calmer board)
	bulletSpreadMul float64 // >1 = wider, less accurate enemy fire
	diveFireMul     float64 // >1 = slower rate of fire while diving
	diveAimMul      float64 // >1 = wider dive targeting (less accurate ram runs)
}

// neutralAggression is the baseline board every baseline constant was tuned
// against. Modes without a difficulty knob (solo, two-player) use it
// regardless of the stored difficulty.
func neutralAggression() enemyAggression {
	return enemyAggression{1, 1, 1, 1}
}

// aggressionFor returns the enemy pressure profile for a difficulty tier.
//
// Board scaling across tiers was measured and shelved: a calmer Easy board
// parks enemies in the static formation — a shooting gallery the Easy CPU
// farms for MORE kills — while a relentless Hard board of mobile divers
// suppresses everyone's score, inverting the rival ordering players
// experience. Difficulty is therefore driven by the CPU skill gap alone
// (see cpuConfigFor), and every tier gets the neutral board.
//
// Past per-tier profiles, kept for reference:
//
//	Easy: {diveIntervalMul: 1.6, bulletSpreadMul: 1.8, diveFireMul: 1.5, diveAimMul: 1.3}
//	Hard: {diveIntervalMul: 0.7, bulletSpreadMul: 0.6, diveFireMul: 0.7, diveAimMul: 0.7}
func aggressionFor(_ Difficulty) enemyAggression {
	return neutralAggression()
}

// aggression returns the active enemy pressure profile for the current match.
func (g *Game) aggression() enemyAggression {
	if g.Mode != ModeSingle {
		return neutralAggression()
	}
	return aggressionFor(g.Difficulty)
}
