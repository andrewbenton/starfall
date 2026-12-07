package game

// World and gameplay constants. All units are world pixels; the renderer
// maps the world onto the canvas. The simulation is fixed-step and fully
// deterministic for a given seed and input script.

const (
	WorldWidth  = 800.0
	WorldHeight = 900.0

	// TickDT is the fixed simulation step used by the game loop.
	TickDT = 1.0 / 60.0

	ShipRadius     = 16.0
	ShipSpeed      = 340.0
	ShipMarginX    = 26.0
	ShipMinY       = WorldHeight * 0.55
	ShipMaxY       = WorldHeight - 34.0
	ShipStartLives = 3

	ShipFireCooldown = 0.22
	ShipMaxBullets   = 2

	BulletSpeed       = 660.0
	BulletRadius      = 4.0
	EnemyBulletSpeed  = 250.0
	EnemyBulletRadius = 4.0

	RespawnDelay   = 1.2
	InvulnDuration = 2.0

	EnemyRadius = 15.0

	FormationTopY     = 96.0
	FormationRowGap   = 58.0
	FormationColGap   = 74.0
	FormationSwayAmpX = 56.0
	FormationSwayAmpY = 8.0

	WaveClearDuration = 2.2
)

// Mode selects who is flying: a human dueling the CPU rival, a human alone
// against the swarm, or local two-player on a shared keyboard.
type Mode int

const (
	ModeSingle Mode = iota
	ModeTwoPlayer
	// ModeSolo is single-player with no CPU opponent: one human ship
	// versus the waves only.
	ModeSolo
)

// Difficulty controls the CPU rival's heuristic skill in single-player.
type Difficulty int

const (
	DifficultyEasy Difficulty = iota
	DifficultyMedium
	DifficultyHard
)

func (d Difficulty) String() string {
	switch d {
	case DifficultyEasy:
		return "Easy"
	case DifficultyMedium:
		return "Medium"
	case DifficultyHard:
		return "Hard"
	}
	return "???"
}

// EnemyType identifies the alien classes.
type EnemyType int

const (
	EnemyGrunt EnemyType = iota
	EnemyWeevil
	EnemyBoss
	// EnemyStageBoss is the singular stage finale: one durable enemy that
	// appears alone on boss waves, after the stage's regular waves are
	// cleared. It is not part of any formation (see boss.go).
	EnemyStageBoss
)

// Points is the score awarded for destroying this enemy class.
func (t EnemyType) Points() int {
	switch t {
	case EnemyGrunt:
		return 50
	case EnemyWeevil:
		return 80
	case EnemyBoss:
		return 150
	case EnemyStageBoss:
		return 1500
	}
	return 0
}
