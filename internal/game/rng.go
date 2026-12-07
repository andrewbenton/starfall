package game

import "math/rand"

// Rand wraps *rand.Rand with the helpers the game needs. Every random
// decision in the simulation flows through a Rand so matches are exactly
// reproducible from a seed.
type Rand struct{ r *rand.Rand }

// NewRand returns a seeded generator.
func NewRand(seed int64) *Rand { return &Rand{r: rand.New(rand.NewSource(seed))} }

// Float returns a uniform value in [0, 1).
func (rg *Rand) Float() float64 { return rg.r.Float64() }

// Range returns a uniform value in [lo, hi).
func (rg *Rand) Range(lo, hi float64) float64 { return lo + rg.Float()*(hi-lo) }

// Int returns a uniform integer in [0, n).
func (rg *Rand) Int(n int) int { return rg.r.Intn(n) }

// Bool reports whether a draw is below p.
func (rg *Rand) Bool(p float64) bool { return rg.Float() < p }

// TriJitter returns a triangular-distribution value in [-1, 1], peaked at 0.
func (rg *Rand) TriJitter() float64 { return rg.Float() + rg.Float() - 1 }
