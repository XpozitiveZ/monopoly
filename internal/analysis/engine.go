// Package analysis evaluates immutable server positions without network or storage.
package analysis

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"monopoly/internal/game"
)

const Version = "rollout-1"

type Config struct {
	Runs     int
	MaxSteps int
	Seed     uint64
}

type Estimate struct {
	Team  int     `json:"team"`
	Share float64 `json:"share"`
	Low   float64 `json:"low"`
	High  float64 `json:"high"`
}
type Forecast struct {
	Algorithm          string     `json:"algorithm"`
	Completed          int        `json:"completed"`
	Unfinished         int        `json:"unfinished"`
	IncompleteFraction float64    `json:"incompleteFraction"`
	Teams              []Estimate `json:"teams"`
	// Indexed by seat, not team. Includes the current round and four more.
	BankruptcyRisk []float64 `json:"bankruptcyRisk5Rounds"`
}
type Comparison struct {
	// Same order as the supplied actions. Only complete pairs contribute.
	Forecasts []Forecast `json:"forecasts"`
	// Change in the acting team's share against the first action.
	Differences []Difference `json:"differences"`
}
type Difference struct {
	Delta         float64  `json:"delta"`
	StandardError *float64 `json:"standardError,omitempty"`
}

var ErrHiddenTrade = errors.New("pending private trade: retain last public estimate")

// Public refuses a private decision rather than leaking its terms into the odds.
func (c Config) Public(ctx context.Context, g *game.State, at time.Time) (Forecast, error) {
	v, _, err := Snapshot(g, at, View{Seat: -1})
	if err != nil {
		return Forecast{}, err
	}
	return c.Evaluate(ctx, v, at)
}

// Evaluate is for trusted positions, including finished replays and a deal's parties.
func (c Config) Evaluate(ctx context.Context, g *game.State, at time.Time) (Forecast, error) {
	r, err := c.run(ctx, g, at, nil)
	if err != nil {
		return Forecast{}, err
	}
	return r.Forecasts[0], nil
}
func (c Config) Compare(ctx context.Context, g *game.State, at time.Time, actions []game.Action) (Comparison, error) {
	if len(actions) < 2 || len(actions) > 128 {
		return Comparison{}, errors.New("expected 2..128 alternatives")
	}
	return c.run(ctx, g, at, actions)
}

func (c Config) run(ctx context.Context, g *game.State, at time.Time, actions []game.Action) (Comparison, error) {
	var out Comparison
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if err := validate(g, at); err != nil {
		return out, err
	}
	if c.Runs < 1 || c.Runs > 100000 || c.MaxSteps < 0 || c.MaxSteps > 100000 {
		return out, errors.New("invalid simulation budget")
	}
	if c.MaxSteps == 0 {
		c.MaxSteps = 10000
	}
	if len(actions) > 0 && (g.Phase == "finished" || g.Automatic()) {
		return out, game.ErrAction
	}
	actorTeam := g.Players[g.Turn].Team
	if len(actions) > 0 {
		actorTeam = g.Players[g.Actor()].Team
	}
	teams := 0
	var alive [5]bool
	for _, p := range g.Players {
		teams = max(teams, p.Team+1)
		alive[p.Team] = alive[p.Team] || p.Status == "active"
	}
	n := max(1, len(actions))
	totals := make([][5]float64, n)
	paired := make([][5]float64, n)
	risks := make([][5]int, n)
	samples := make([][5]bool, n)
	sumSquares := make([]float64, n)
	complete := 0
	for sample := 0; sample < c.Runs; sample++ {
		if err := ctx.Err(); err != nil {
			return Comparison{}, err
		}
		ok := true
		for j := range n {
			dice := rand.New(rand.NewPCG(c.Seed, uint64(sample)))
			policy := rand.New(rand.NewPCG(^c.Seed, uint64(sample)))
			v := g.Fork(dice.IntN)
			if len(actions) > 0 {
				if err := v.Apply(v.Actor(), actions[j], at); err != nil {
					return Comparison{}, fmt.Errorf("alternative %d: %w", j, err)
				}
			}
			samples[j] = [5]bool{}
			if err := rollout(ctx, v, at, c.MaxSteps, policy, g.Round+5, &samples[j]); err != nil {
				return Comparison{}, err
			}
			if v.Phase != "finished" {
				ok = false
				continue
			}
			paired[j] = [5]float64{}
			count := 0
			for t := range teams {
				if v.Won(t) {
					count++
				}
			}
			if count == 0 {
				return Comparison{}, errors.New("finished position without winner")
			}
			for t := range teams {
				if v.Won(t) {
					paired[j][t] = 1 / float64(count)
				}
			}
		}
		if !ok {
			continue
		}
		complete++
		for j := range n {
			for i := range g.Players {
				if g.Active(i) && samples[j][i] {
					risks[j][i]++
				}
			}
			for t := range teams {
				totals[j][t] += paired[j][t]
			}
			delta := paired[j][actorTeam] - paired[0][actorTeam]
			sumSquares[j] += delta * delta
		}
	}
	for j := range n {
		f := Forecast{Algorithm: Version, Completed: complete, Unfinished: c.Runs - complete, IncompleteFraction: float64(c.Runs-complete) / float64(c.Runs)}
		if complete > 0 {
			m := float64(complete)
			for i := range g.Players {
				f.BankruptcyRisk = append(f.BankruptcyRisk, float64(risks[j][i])/m)
			}
			for t := range teams {
				p := totals[j][t] / m
				// Hoeffding for bounded fractional win shares, including shared wins.
				radius := math.Sqrt(math.Log(40) / (2 * m))
				if !alive[t] || g.Phase == "finished" {
					radius = 0
				}
				f.Teams = append(f.Teams, Estimate{t, p, max(0, p-radius), min(1, p+radius)})
			}
			if len(actions) > 0 {
				d := Difference{Delta: (totals[j][actorTeam] - totals[0][actorTeam]) / m}
				if complete > 1 {
					se := math.Sqrt(max(0, sumSquares[j]-m*d.Delta*d.Delta) / (m * (m - 1)))
					d.StandardError = &se
				}
				out.Differences = append(out.Differences, d)
			}
		}
		out.Forecasts = append(out.Forecasts, f)
	}
	return out, nil
}

func validate(g *game.State, at time.Time) error {
	if g == nil || len(g.Fields) != 40 || len(g.Players) < 2 || len(g.Players) > 5 || g.Turn < 0 || g.Turn >= len(g.Players) || at.Before(g.Started) {
		return errors.New("invalid position or snapshot time")
	}
	for _, p := range g.Players {
		if p.Team < 0 || p.Team >= len(g.Players) || p.Position < 0 || p.Position >= 40 {
			return errors.New("invalid player")
		}
	}
	if g.Phase == "auction" && g.Auction == nil || g.Auction != nil && len(g.Auction.Queue) == 0 {
		return errors.New("empty auction")
	}
	if g.Phase == "trade" && g.Deal == nil {
		return ErrHiddenTrade
	}
	switch g.Phase {
	case "portal", "speedChoice":
		if len(g.Portal) == 0 {
			return errors.New("empty destinations")
		}
		for _, k := range g.Portal {
			if k < 0 || k >= len(g.Fields) {
				return errors.New("invalid destination")
			}
		}
	case "rent", "debt", "bankruptcy":
		if g.Payment == nil {
			return errors.New("missing payment")
		}
	case "chance":
		if g.Chance == nil {
			return errors.New("missing chance")
		}
	case "wheelResult":
		if g.Wheel == nil {
			return errors.New("missing result")
		}
	case "dice", "moving":
		if len(g.Dice) < 2 {
			return errors.New("missing dice")
		}
	case "roll", "buy", "auction", "trade", "roulette", "jackpot", "portalOffer", "finished":
	default:
		return errors.New("unknown phase")
	}
	for k, f := range g.Fields {
		if f.Index != k || f.Owner != nil && !g.Active(*f.Owner) {
			return errors.New("invalid field or owner")
		}
	}
	if g.Phase != "finished" && !g.Active(g.Actor()) {
		return errors.New("invalid actor")
	}
	return nil
}

// Virtual time includes both automatic transitions and thinking time. Never
// fast-forward through the end of a timed game or an existing deadline.
func rollout(ctx context.Context, g *game.State, now time.Time, limit int, r *rand.Rand, horizon int, bankrupt *[5]bool) error {
	offered := g.Phase == "trade"
	record := func() {
		for i, p := range g.Players {
			bankrupt[i] = p.Status == "bankrupt"
		}
	}
	defer func() {
		if horizon > 0 {
			record()
		}
	}()
	for step := 0; step < limit && g.Phase != "finished"; step++ {
		if horizon > 0 && g.Round >= horizon {
			record()
			horizon = 0
		}
		if step%32 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		due := g.NextDeadline()
		if g.Automatic() || due != nil && !due.After(now) {
			if due == nil || !g.Expire(later(now, *due)) {
				return errors.New("invalid automatic transition")
			}
			now = later(now, *due)
			continue
		}
		i := g.Actor()
		a := choose(g, r, !offered, now)
		delay := 2 * time.Second
		if g.Phase == "trade" || a.Type == "propose" {
			delay = 5 * time.Second
		}
		next := now.Add(delay)
		if due != nil && !next.Before(*due) {
			now = *due
			g.Expire(now)
			continue
		}
		if a.Type == "propose" {
			offered = true
		}
		if a.Type == "roll" {
			offered = false
		}
		if err := g.Apply(i, a, next); err != nil {
			return fmt.Errorf("%s/%s: %w", g.Phase, a.Type, err)
		}
		now = next
	}
	return nil
}
func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
