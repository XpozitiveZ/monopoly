package analysis

import "monopoly/internal/game"

// Observation contains no account or room identifiers. Outcome is used only
// after forecasting the earlier position, never as input to the simulator.
type Observation struct {
	Prediction, Equal, Capital, Outcome []float64
}

func Observe(g *game.State, f Forecast, winners []int) Observation {
	var o Observation
	sum, active := 0, 0
	var assets [5]int
	var alive [5]bool
	for i, p := range g.Players {
		if !g.Active(i) {
			continue
		}
		if !alive[p.Team] {
			active++
		}
		alive[p.Team] = true
		a := g.Assets(i)
		assets[p.Team] += a
		sum += a
	}
	for _, part := range f.Teams {
		even, capital, y := 0., 0., 0.
		if alive[part.Team] {
			even = 1 / float64(active)
			capital = even
			if sum > 0 {
				capital = float64(assets[part.Team]) / float64(sum)
			}
		}
		for _, team := range winners {
			if team == part.Team {
				y = 1 / float64(len(winners))
			}
		}
		o.Prediction = append(o.Prediction, part.Share)
		o.Equal = append(o.Equal, even)
		o.Capital = append(o.Capital, capital)
		o.Outcome = append(o.Outcome, y)
	}
	return o
}

type Score struct {
	Model, Equal, Capital, Adjusted float64
}
type Report struct {
	Training, Holdout int
	ModelWeight       float64
	Brier             Score
}

// Calibrate fits a convex blend with uniform odds on older matches. The
// most recent fifth is held out. Input must contain one point per match.
func Calibrate(data []Observation) (Report, bool) {
	if len(data) < 2 {
		return Report{}, false
	}
	split := len(data) * 4 / 5
	var xy, xx float64
	for _, o := range data[:split] {
		for i, y := range o.Outcome {
			x := o.Prediction[i] - o.Equal[i]
			xy += x * (y - o.Equal[i])
			xx += x * x
		}
	}
	w := 1.
	if xx > 0 {
		w = min(1., max(0., xy/xx))
	}
	n := float64(len(data) - split)
	var b Score
	for _, o := range data[split:] {
		for i, y := range o.Outcome {
			loss := func(x float64) float64 { return (x - y) * (x - y) / n }
			b.Model += loss(o.Prediction[i])
			b.Equal += loss(o.Equal[i])
			b.Capital += loss(o.Capital[i])
			b.Adjusted += loss(w*o.Prediction[i] + (1-w)*o.Equal[i])
		}
	}
	return Report{split, int(n), w, b}, true
}
