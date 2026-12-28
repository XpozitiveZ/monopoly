package game

import "time"

type WheelResult struct {
	Number  int   `json:"number"`
	Amount  int   `json:"amount"`
	Bullets int   `json:"bullets"`
	Faces   []int `json:"faces"`
	Shot    bool  `json:"shot"`
}

func (g *State) addDirection() {
	var used [40]bool
	used[20] = true
	for _, k := range g.Portal {
		used[k] = true
	}
	n := g.random(39 - len(g.Portal))
	for i, x := range used {
		if !x {
			if n == 0 {
				g.Portal = append(g.Portal, i)
				return
			}
			n--
		}
	}
}
func (g *State) spin(a Action, now time.Time) error {
	if a.Bullets < 1 || a.Bullets > 5 {
		return ErrAction
	}
	n := g.random(6) + 1
	g.Wheel = &WheelResult{Number: n, Bullets: a.Bullets, Shot: n <= a.Bullets}
	if !g.Wheel.Shot {
		g.Wheel.Amount = 1000 * a.Bullets
	}
	g.phase("wheelResult", now, 4*time.Second)
	return nil
}
func (g *State) jackpot(a Action, now time.Time) error {
	if len(a.Faces) < 1 || len(a.Faces) > 6 {
		return ErrAction
	}
	var marked [7]bool
	for _, v := range a.Faces {
		if v < 1 || v > 6 || marked[v] {
			return ErrAction
		}
		marked[v] = true
	}
	n := g.random(6) + 1
	g.Wheel = &WheelResult{Number: n, Faces: a.Faces}
	if marked[n] {
		g.Wheel.Amount = (7 - len(a.Faces)) * 1000
	}
	g.phase("wheelResult", now, 3*time.Second)
	return nil
}
func (g *State) endWheel(now time.Time) {
	w := g.Wheel
	if w.Shot {
		g.Eliminate(g.Turn, "shot", now)
		return
	}
	if w.Bullets > 0 {
		g.log(g.Turn, "рулетка: осечка · +%dk", w.Amount)
	} else {
		g.log(g.Turn, "джекпот: выпало %d · +%dk", w.Number, w.Amount)
	}
	g.Players[g.Turn].Balance += w.Amount
	g.finish(now)
}
