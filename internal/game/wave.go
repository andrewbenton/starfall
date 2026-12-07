package game

// StageWaves is the number of waves per stage. The last wave of each stage
// is the stage finale — a boss wave headlined by the singular stage boss.
const StageWaves = 5

// IsBossWave reports whether the given wave number is a stage-finale boss
// wave: every StageWaves-th wave. Regular waves never contain a stage boss.
func IsBossWave(wave int) bool { return wave%StageWaves == 0 }

// Stage returns the 1-based stage number containing the given wave: waves
// 1..StageWaves belong to stage 1, StageWaves+1..2*StageWaves to stage 2,
// and so on. Wave numbers below 1 (before the first wave, e.g. at the menu)
// report stage 1. The renderer derives each stage's visual identity from it;
// it is a pure function and never touches simulation state.
func Stage(wave int) int {
	if wave < 1 {
		wave = 1
	}
	return (wave + StageWaves - 1) / StageWaves
}

// startWave spawns the next wave of enemies. Regular waves are formations
// whose size and dive aggression scale with the wave number; every
// StageWaves-th wave is the stage finale, where the singular stage boss
// appears alone after the stage's regular waves have been cleared.
func (g *Game) startWave() {
	g.Wave++
	if (g.Wave-1)%StageWaves == 0 {
		// First wave of a new stage: refresh the per-stage drop budget.
		g.stageDropBudget = stageDropCap(g.Difficulty)
	}
	if IsBossWave(g.Wave) {
		g.spawnStageBoss()
		g.assignWaveDrops()
		return
	}
	cols := 6
	switch {
	case g.Wave >= 5:
		cols = 8
	case g.Wave >= 3:
		cols = 7
	}
	rows := 3
	if g.Wave >= 4 {
		rows = 4
	}
	g.formationCols = cols
	g.Enemies = g.Enemies[:0]

	id := 0
	for row := 0; row < rows; row++ {
		etype := EnemyGrunt
		switch {
		case row == 0:
			etype = EnemyBoss // front row: the marching boss class
		case row == 1 && rows >= 3:
			etype = EnemyWeevil
		}
		for col := 0; col < cols; col++ {
			e := &Enemy{
				ID:          g.nextEnemyID,
				Type:        etype,
				State:       EnemyEntering,
				EntryT:      float64(id) * 0.12,
				Col:         col,
				Row:         row,
				X:           WorldWidth/2 + float64(col-(cols-1)/2)*FormationColGap + g.rng.Range(-40, 40),
				Y:           -60.0,
				HP:          1,
				MaxHP:       1,
				wigglePhase: float64(g.nextEnemyID) * 1.7,
			}
			g.nextEnemyID++
			g.Enemies = append(g.Enemies, e)
			id++
		}
	}
	g.diveTimer = 2.0
	g.assignWaveDrops()
}

// formationSize reports how many enemies a wave with the given parameters
// contains (exported for tests and the HUD). Boss waves hold the stage boss
// alone.
func (g *Game) waveSize(wave int) int {
	if IsBossWave(wave) {
		return 1
	}
	cols := 6
	switch {
	case wave >= 5:
		cols = 8
	case wave >= 3:
		cols = 7
	}
	rows := 3
	if wave >= 4 {
		rows = 4
	}
	return cols * rows
}
