package analysis

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"monopoly/internal/game"
)

type Review struct {
	Mark    string  `json:"mark"`
	Loss    float64 `json:"loss"` // fraction of a win, not percentage points
	Best    string  `json:"best,omitempty"`
	Checked int     `json:"checked,omitempty"`
}

// ReviewMove sees only the position before the action. Never evaluate the
// quality of a decision from the actual dice or card that followed it.
func ReviewMove(ctx context.Context, g *game.State, at time.Time, actual game.Action) *Review {
	switch actual.Type {
	case "dismissChance", "dismissWheel":
		return &Review{Mark: "book"}
	case "surrender":
		if g.Phase == "bankruptcy" {
			return &Review{Mark: "book"}
		}
		return nil
	case "cancelTrade":
		return nil
	}
	if validate(g, at) != nil || g.Automatic() || g.Phase == "finished" {
		return nil
	}
	candidates := []game.Action{actual}
	add := func(a game.Action) {
		if len(candidates) >= 6 {
			return
		}
		if !slices.ContainsFunc(candidates, func(b game.Action) bool {
			return a.Type == b.Type && a.Index == b.Index && a.Bullets == b.Bullets && len(a.Faces) == len(b.Faces)
		}) {
			candidates = append(candidates, a)
		}
	}
	i := g.Actor()
	// Include the local policy's preferred destination before sampling a
	// large portal/triple choice. Do not privilege the first board indices.
	if g.Phase == "portal" || g.Phase == "speedChoice" {
		add(choose(g, rand.New(rand.NewPCG(42, 1)), false, at))
		if slices.Contains(g.Allowed(i), "addDirection") {
			add(game.Action{Type: "addDirection"})
		}
	}
	for _, op := range g.Allowed(i) {
		switch op {
		case "surrender", "propose", "cancelTrade":
			continue
		case "accept", "decline":
			add(game.Action{Type: op, TradeID: g.Deal.ID})
		case "jump":
			for _, j := range rand.New(rand.NewPCG(42, 2)).Perm(len(g.Portal)) {
				add(game.Action{Type: op, Index: g.Portal[j]})
			}
		case "spin":
			for n := 1; n <= 5; n++ {
				add(game.Action{Type: op, Bullets: n})
			}
		case "jackpot":
			// All subsets of the same size have identical odds.
			for n := 1; n <= 6; n++ {
				add(game.Action{Type: op, Faces: []int{1, 2, 3, 4, 5, 6}[:n]})
			}
		default:
			add(game.Action{Type: op})
		}
	}
	for k, f := range g.Fields {
		for _, op := range g.Options(i, f) {
			if g.Phase == "roll" && (op == "sell" || op == "mortgage") {
				continue
			}
			add(game.Action{Type: op, Index: k})
		}
	}
	if len(candidates) == 1 {
		if actual.Type == "roll" {
			return &Review{Mark: "dice"}
		}
		return &Review{Mark: "book"}
	}
	// Shortlist a challenger on independent seeds. Large choice sets are
	// explicitly reported as partial comparisons, never exhaustive searches.
	if len(candidates) > 2 {
		initial, err := (Config{Runs: 64, Seed: 17}).Compare(ctx, g, at, candidates)
		if err != nil || len(initial.Differences) == 0 {
			return nil
		}
		best := 1
		for j := 2; j < len(candidates); j++ {
			if initial.Differences[j].Delta > initial.Differences[best].Delta {
				best = j
			}
		}
		candidates[1] = candidates[best]
	}
	result, err := (Config{Runs: 1024, Seed: 73}).Compare(ctx, g, at, candidates[:2])
	if err != nil || len(result.Differences) < 2 || result.Forecasts[0].Completed < 922 {
		return nil
	}
	d := result.Differences[1]
	margin := 1.96 * *d.StandardError
	r := &Review{Mark: "★", Checked: len(candidates), Loss: max(0, d.Delta)}
	if d.Delta > 0 {
		r.Best = describe(g, candidates[1])
	}
	switch {
	case d.Delta+margin < -0.03:
		r.Mark = "!"
		if actual.Type == "accept" && d.Delta+margin < -0.08 {
			after := g.Fork(func(int) int { return 0 })
			if after.Apply(i, actual, at) == nil && after.Assets(i) < g.Assets(i) {
				r.Mark = "!!"
			}
		}
	case math.Abs(d.Delta) <= margin:
		if d.Delta+margin >= .03 {
			return nil
		}
	case d.Delta > 0:
		r.Mark = "✓"
		for _, limit := range []struct {
			value float64
			mark  string
		}{{.03, "?!"}, {.08, "?"}, {.15, "??"}} {
			if d.Delta-margin >= limit.value {
				r.Mark = limit.mark
			} else if d.Delta+margin >= limit.value {
				return nil
			}
		}
	}
	return r
}

func describe(g *game.State, a game.Action) string {
	label := map[string]string{"roll": "Бросить кубики", "release": "Выйти из тюрьмы", "buy": "Купить", "auction": "На аукцион", "declineBuy": "Отказаться", "accept": "Принять договор", "decline": "Отклонить договор", "bid": "Ставка", "pass": "Пас", "jump": "Перейти", "build": "Строить", "sell": "Продать постройку", "mortgage": "Заложить", "redeem": "Выкупить", "openPortal": "Открыть портал", "skipCorner": "Отказаться", "addDirection": "Ещё направление", "spin": "Крутить", "jackpot": "Выбрать грани"}[a.Type]
	switch a.Type {
	case "build", "sell", "mortgage", "redeem", "jump":
		return label + " · " + g.Fields[a.Index].Name
	case "spin":
		return fmt.Sprintf("%s · %d/6", label, a.Bullets)
	case "jackpot":
		return fmt.Sprintf("%s · %d/6", label, len(a.Faces))
	}
	return label
}
