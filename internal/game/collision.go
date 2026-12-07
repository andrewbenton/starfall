package game

// CirclesHit reports whether two circles overlap (touching counts).
func CirclesHit(x1, y1, r1, x2, y2, r2 float64) bool {
	dx, dy := x2-x1, y2-y1
	rr := r1 + r2
	return dx*dx+dy*dy <= rr*rr
}

// resolveCollisions applies bullet/enemy/ship interactions for one tick and
// compacts dead entities out of the slices.
func (g *Game) resolveCollisions() {
	for _, b := range g.Bullets {
		if b.Dead {
			continue
		}
		if b.FromEnemy {
			for _, s := range g.Ships {
				if s.State != ShipActive || s.InvulnT > 0 {
					continue
				}
				if CirclesHit(b.X, b.Y, EnemyBulletRadius, s.X, s.Y, ShipRadius) {
					b.Dead = true
					g.hitShip(s)
					break
				}
			}
			continue
		}
		for _, e := range g.Enemies {
			if e.Dead || !e.Active {
				continue
			}
			if CirclesHit(b.X, b.Y, BulletRadius, e.X, e.Y, e.Radius()) {
				b.Dead = true
				e.HP--
				if e.HP <= 0 {
					e.Dead = true
					if s := g.shipByID(b.Owner); s != nil {
						s.Score += e.Type.Points()
						s.Kills++
					}
					g.maybeDropPowerup(e)
				}
				break
			}
		}
	}
	// Ship vs enemy body: the enemy takes a hit (the stage boss survives
	// with fewer HP) and the ship is hurt; neither scores.
	for _, s := range g.Ships {
		if s.State != ShipActive || s.InvulnT > 0 {
			continue
		}
		for _, e := range g.Enemies {
			if e.Dead || !e.Active {
				continue
			}
			if CirclesHit(s.X, s.Y, ShipRadius, e.X, e.Y, e.Radius()) {
				e.HP--
				if e.HP <= 0 {
					e.Dead = true
				}
				g.hitShip(s)
				break
			}
		}
	}
	g.compact()
}

// hitShip removes one life from a ship and starts respawn or elimination.
// Powerup levels are lost with the hit: they stack until death.
func (g *Game) hitShip(s *Ship) {
	s.Lives--
	s.MultiLevel = 0
	s.SpreadLevel = 0
	s.MissileLevel = 0
	s.SpeedLevel = 0
	if s.Lives <= 0 {
		s.State = ShipEliminated
		s.ElimT = g.Time
		return
	}
	s.State = ShipWaitingRespawn
	s.RespawnT = RespawnDelay
}

func (g *Game) shipByID(id int) *Ship {
	if id >= 0 && id < len(g.Ships) {
		return g.Ships[id]
	}
	return nil
}

// compact removes dead bullets and enemies, reusing the backing arrays.
func (g *Game) compact() {
	b := g.Bullets[:0]
	for _, x := range g.Bullets {
		if !x.Dead {
			b = append(b, x)
		}
	}
	g.Bullets = b

	e := g.Enemies[:0]
	for _, x := range g.Enemies {
		if !x.Dead {
			e = append(e, x)
		}
	}
	g.Enemies = e

	p := g.Powerups[:0]
	for _, x := range g.Powerups {
		if !x.Dead {
			p = append(p, x)
		}
	}
	g.Powerups = p
}
