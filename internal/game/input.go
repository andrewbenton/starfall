package game

// Input is one tick of continuous control for a single ship. Holding Fire
// autofires subject to the ship's cooldown and bullet cap.
type Input struct {
	Left, Right, Up, Down, Fire bool
}

// Action is a discrete user command (menus, pause, restart). The web layer
// maps keyboard events onto actions; tests can drive them directly.
type Action int

const (
	ActionNone Action = iota
	ActionPause
	ActionSelectSingle
	ActionSelectSolo
	ActionSelectTwoPlayer
	ActionSelectEasy
	ActionSelectMedium
	ActionSelectHard
	ActionRestart
	ActionBackToMenu
	ActionOptions
	ActionOptPrev
	ActionOptNext
	ActionOptDec
	ActionOptInc
)
