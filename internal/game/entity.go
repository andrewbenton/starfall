package game

// ShipState describes the lifecycle of a player/CPU ship.
type ShipState int

const (
	ShipActive ShipState = iota
	ShipWaitingRespawn
	ShipEliminated
)

// Ship is a player-controlled or CPU-controlled vessel. Ship 0 is always
// player one; ship 1 is player two (two-player mode) or the CPU rival
// (single-player mode).
type Ship struct {
	ID        int
	IsCPU     bool
	X, Y      float64
	Lives     int
	State     ShipState
	ElimT     float64 // sim time the ship ran out of lives (zero while alive)
	Cooldown  float64 // seconds until the next shot is allowed
	RespawnT  float64
	InvulnT   float64
	Score     int
	Kills     int
	Dodges    int     // successful evasion maneuvers committed (stat/testing)
	AimOffset float64 // radians; set by the CPU brain, zero for humans

	// Powerup levels (powerup.go): weapon stacks and engine speed. They
	// stack while the ship lives and reset to zero when it is hit.
	MultiLevel   int
	SpreadLevel  int
	MissileLevel int
	SpeedLevel   int

	brain *cpuBrain // nil for human ships
}

// Bullet is a projectile. Owner is the firing ship's ID, or -1 for enemy
// fire.
type Bullet struct {
	ID        int
	Owner     int
	FromEnemy bool
	X, Y      float64
	VX, VY    float64
	Dead      bool
	Homing    bool // missile: steers toward the nearest enemy each tick
}

// EnemyState is the current behavior of an enemy.
type EnemyState int

const (
	EnemyEntering    EnemyState = iota // flying in from off-screen to its slot
	EnemyInFormation                   // locked to a formation slot
	EnemyDiving                        // attacking along a Bezier path
	EnemyReturning                     // flying back to its slot after a dive
	EnemyHovering                      // stage boss: drifts and fires bursts (boss.go)
)

// Enemy is one member of the alien formation.
type Enemy struct {
	ID       int
	Type     EnemyType
	State    EnemyState
	Active   bool // false until the staggered entry delay elapses
	EntryT   float64
	Col, Row int
	X, Y     float64
	VX, VY   float64 // per-tick velocity estimate (used for CPU lead targeting)
	Dead     bool

	// Dive animation: quadratic Bezier from P0 through C to P2, t in [0,1].
	diveP0X, diveP0Y float64
	diveCX, diveCY   float64
	diveP2X, diveP2Y float64
	diveT, diveDur   float64
	fireT            float64

	// Per-type movement pattern parameters (see patterns.go). wigglePhase
	// desynchronizes weevil formation wiggles; diveAmp/Freq/Phase shape the
	// weevil's serpentine dive.
	wigglePhase                  float64
	diveAmp, diveFreq, divePhase float64

	// Durability. Formation enemies die to a single hit; the stage boss soaks
	// many (see boss.go).
	HP, MaxHP int

	// CarriesDrop marks one of the random enemies a wave designates as a
	// powerup carrier (powerup.go): shooting it drops a pickup, shooting
	// anyone else drops nothing.
	CarriesDrop bool

	// Stage boss fight state (boss.go): bossVariant selects the archetype
	// this stage's boss flies; burstStart is the sim time the stinger's
	// current burst began; burstShot and bossAux count scheduled events for
	// the active variant (shots-in-burst, ring/cycle/phase index, and each
	// variant's secondary event); the two seeds desynchronize the boss's
	// drift, aim sweep, and schedule phases.
	burstStart            float64
	burstShot             int
	bossVariant           int
	bossAux               int
	driftPhase, sweepSeed float64
}

// Radius is the enemy's collision radius. The stage boss is a large target;
// formation enemies share the standard radius.
func (e *Enemy) Radius() float64 {
	if e.Type == EnemyStageBoss {
		return EnemyRadius * 1.8
	}
	return EnemyRadius
}
