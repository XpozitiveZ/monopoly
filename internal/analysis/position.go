package analysis

import (
	"errors"
	"time"

	"monopoly/internal/game"
)

type PlayerFacts struct {
	Seat        int        `json:"seat"`
	Team        int        `json:"team"`
	Cash        int        `json:"cash"`
	Assets      int        `json:"assets"`
	Liquidation int        `json:"liquidation"`
	Owes        int        `json:"owes"`
	Receivable  int        `json:"receivable"`
	Mortgages   []Mortgage `json:"mortgages,omitempty"`
	Monopolies  []string   `json:"monopolies,omitempty"`
	BlockedBy   []int      `json:"blockedBy,omitempty"`
}
type Mortgage struct {
	Field  int `json:"field"`
	Redeem int `json:"redeem"`
	Turns  int `json:"turns"` // zero: perpetual
}

// Facts separates valuation from spendable funds. BlockedBy lists the last
// missing lot of a group when another player owns it.
func Facts(g *game.State) []PlayerFacts {
	out := make([]PlayerFacts, len(g.Players))
	for i, p := range g.Players {
		x := PlayerFacts{Seat: i, Team: p.Team, Cash: p.Balance, Assets: g.Assets(i), Liquidation: g.Liquidation(i)}
		if d := g.Payment; d != nil {
			if g.Turn == i {
				x.Owes = d.Fee
			}
			if d.Owner == i {
				x.Receivable = d.Fee
			}
		}
		seen := map[string]bool{}
		for k, f := range g.Fields {
			if f.Owner == nil || *f.Owner != i {
				continue
			}
			if f.Mortgaged {
				x.Mortgages = append(x.Mortgages, Mortgage{k, f.Redeem, f.MortgageTurns})
			}
			if seen[f.Group] {
				continue
			}
			seen[f.Group] = true
			missing, last := 0, 0
			for j, other := range g.Fields {
				if other.Group == f.Group && (other.Owner == nil || *other.Owner != i) {
					missing++
					last = j
				}
			}
			if missing == 0 {
				x.Monopolies = append(x.Monopolies, f.Group)
			}
			if missing == 1 && g.Fields[last].Owner != nil {
				x.BlockedBy = append(x.BlockedBy, last)
			}
		}
		out[i] = x
	}
	return out
}

type RollDistribution struct {
	Outcomes int `json:"outcomes"`
	// Direct counts and decision counts partition Outcomes with NoMove.
	Direct       [40]int  `json:"direct"`
	NoMove       int      `json:"noMove"`
	Jail         int      `json:"sentToJail"`
	Extra        int      `json:"extraBeforeLanding"`
	Express      int      `json:"express"`
	Choices      []Choice `json:"choices"`
	ExpectedRent float64  `json:"expectedDirectRent"`
	RentRisk     float64  `json:"directRentAboveCash"`
}
type Choice struct {
	Dice   []int  `json:"dice"`
	Kind   string `json:"kind"`
	Fields []int  `json:"fields"`
}

// Rolls enumerates the initial landing only. It never assumes a uniform
// decision on a bus/triple or reads a future card. Later effects are sampled
// by Evaluate. The optional express leg is not another independent throw.
func Rolls(g *game.State, at time.Time) (RollDistribution, error) {
	var d RollDistribution
	if err := validate(g, at); err != nil {
		return d, err
	}
	if g.Phase != "roll" {
		return d, errors.New("expected roll phase")
	}
	d.Outcomes = 36
	if g.RollSize() == 3 {
		d.Outcomes *= 6
	}
	i := g.Turn
	for code := 0; code < d.Outcomes; code++ {
		digits := code
		v := g.Fork(func(n int) int { x := digits % n; digits /= n; return x })
		if err := v.Apply(i, game.Action{Type: "roll"}, at); err != nil {
			return RollDistribution{}, err
		}
		v.Expire(*v.NextDeadline())
		if v.Extra {
			d.Extra++
		}
		if v.Express {
			d.Express++
		}
		switch v.Phase {
		case "speedChoice":
			d.Choices = append(d.Choices, Choice{v.Dice, v.Speed, v.Portal})
		case "moving":
			p := v.Players[i]
			k := (p.Position + v.Travel + 40) % 40
			if v.EndsAt != nil && !v.Deadline.Before(*v.EndsAt) {
				d.NoMove++
				continue
			}
			d.Direct[k]++
			// Resolve on the copy to reuse shield, multiplier and team rules.
			v.Expire(*v.NextDeadline())
			if v.Players[i].Jail > 0 {
				d.Jail++
			}
			if bill := v.Payment; bill != nil && bill.Owner >= 0 && bill.Index == k {
				d.ExpectedRent += float64(bill.Fee)
				if bill.Fee > v.Players[i].Balance {
					d.RentRisk++
				}
			}
		default:
			if v.Players[i].Jail > g.Players[i].Jail {
				d.Jail++
			}
			d.NoMove++
		}
	}
	d.ExpectedRent /= float64(d.Outcomes)
	d.RentRisk /= float64(d.Outcomes)
	return d, nil
}
