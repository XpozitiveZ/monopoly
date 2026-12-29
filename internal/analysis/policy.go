package analysis

import (
	"math/rand/v2"
	"slices"
	"time"

	"monopoly/internal/game"
)

// LocalAction reuses the rollout policy only for the offline opponent.
// Do not propose the same trade again immediately after a refusal.
func LocalAction(g *game.State, now time.Time) game.Action {
	return localAction(g, now, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
}

func localAction(g *game.State, now time.Time, r *rand.Rand) game.Action {
	last := g.Players[g.Actor()].LastOfferRound
	return choose(g, r, last == 0 || g.Round-last >= 3, now)
}

// These are forecasting assumptions, not extra rules or instructions to a model.
func choose(g *game.State, r *rand.Rand, mayOffer bool, now time.Time) game.Action {
	i := g.Actor()
	p := g.Players[i]
	action := func(kind string) game.Action { return game.Action{Type: kind} }
	switch g.Phase {
	case "roll":
		if p.Jail > 0 && p.Balance > 4000 && g.Round < 12 {
			return action("release")
		}
		best := action("roll")
		score := 0
		for k := range g.Fields {
			f := &g.Fields[k]
			if f.Owner == nil || *f.Owner != i {
				continue
			}
			if !f.Mortgaged && (len(f.Rent) == 0 || f.Level == 5 || p.Balance < f.Cost) {
				continue
			}
			for _, op := range g.Options(i, *f) {
				value := 0
				switch op {
				case "redeem":
					if f.MortgageTurns == 1 || p.Balance-f.Redeem >= 1200 {
						value = 100 + f.Price/10
					}
				case "build":
					if p.Balance-f.Cost >= 600 || f.Level >= 2 {
						value = 1000 * (f.Rent[f.Level+1] - g.Rate(*f)) / f.Cost
					}
				}
				if value > score {
					best = game.Action{Type: op, Index: k}
					score = value
				}
			}
		}
		if score > 0 {
			return best
		}
		if mayOffer && r.IntN(3) == 0 {
			if deal, ok := proposal(g, i); ok {
				return deal
			}
		}
		return best
	case "trade":
		d := g.Deal
		a := action("decline")
		a.TradeID = d.ID
		// Compare both holdings after the actual transfer, including lost monopolies.
		after := g.Fork(func(int) int { return 0 })
		if after.Apply(i, game.Action{Type: "accept", TradeID: d.ID}, now) == nil {
			gain := value(after, i) - value(g, i)
			if gain >= 0 || gain >= -300 && r.IntN(4) == 0 {
				a.Type = "accept"
			}
		}
		return a
	case "buy":
		f := g.Fields[p.Position]
		if p.Balance >= g.PurchasePrice && (p.Balance-g.PurchasePrice >= 500 || interest(g, i, f) > f.Price || r.IntN(3) == 0) {
			return action("buy")
		}
		if g.ModeID == "retro" {
			return action("declineBuy")
		}
		return action("auction")
	case "auction":
		if g.Auction.Price <= min(p.Balance, interest(g, i, g.Fields[g.Auction.Index])+r.IntN(3)*100) {
			return action("bid")
		}
		return action("pass")
	case "debt", "rent":
		if p.Balance >= g.Payment.Fee {
			if g.Phase == "rent" {
				return action("payRent")
			}
			return action("payDebt")
		}
		// Prefer shedding the least income per unit of cash raised.
		best := action("surrender")
		cost := int(^uint(0) >> 1)
		for k, f := range g.Fields {
			for _, op := range g.Options(i, f) {
				loss := g.Rate(f)
				cash := f.Mortgage
				if op == "sell" {
					cash = f.Cost
					f.Level--
					loss -= g.Rate(f)
				}
				ratio := 1000 * loss / max(1, cash)
				if ratio < cost {
					cost = ratio
					best = game.Action{Type: op, Index: k}
				}
			}
		}
		return best
	case "portalOffer":
		return action("openPortal")
	case "portal", "speedChoice":
		best, score := 0, -1<<30
		for _, k := range g.Portal {
			f := g.Fields[k]
			v := 0
			switch f.Kind {
			case "start":
				v = 1000
			case "jackpot":
				v = 2000
			case "tax", "fine":
				v = -f.Tax
			case "police":
				v = -500
			case "property":
				if f.Owner == nil && p.Balance >= f.Price {
					v = interest(g, i, f) - f.Price + 300
				} else if f.Owner != nil && g.Players[*f.Owner].Team != p.Team {
					v = -g.Rate(f)
					if len(f.Multipliers) > 0 {
						v *= 7
					}
				}
			}
			if v > score {
				best, score = k, v
			}
		}
		if g.Phase == "portal" && score < -500 && len(g.Portal) < 39 && p.Balance >= 500 {
			return action("addDirection")
		}
		return game.Action{Type: "jump", Index: best}
	case "jackpot":
		return game.Action{Type: "jackpot", Faces: []int{1, 2, 3, 4}}
	case "roulette":
		if p.Balance < 500 && g.Liquidation(i) < 1500 {
			return game.Action{Type: "spin", Bullets: 2}
		}
		return action("skipCorner")
	case "bankruptcy":
		return action("surrender")
	}
	return game.Action{}
}

func interest(g *game.State, i int, f game.Field) int {
	owned, total := 0, 0
	for k := range g.Fields {
		x := &g.Fields[k]
		if x.Group != f.Group {
			continue
		}
		total++
		if x.Owner != nil && *x.Owner == i {
			owned++
		}
	}
	if owned+1 == total {
		return f.Price * 3 / 2
	}
	return f.Price + owned*f.Price/5
}

func value(g *game.State, i int) int {
	score := g.Assets(i)
	for _, f := range g.Fields {
		if f.Owner != nil && *f.Owner == i {
			score += 2 * g.Rate(f)
		}
	}
	return score
}

func proposal(g *game.State, i int) (game.Action, bool) {
	for k, f := range g.Fields {
		if f.Owner == nil || *f.Owner == i || f.Mortgaged || len(f.Rent) == 0 {
			continue
		}
		price := interest(g, i, f)
		if price != f.Price*3/2 || g.Players[i].Balance < price+500 {
			continue
		}
		if slices.ContainsFunc(g.Fields, func(x game.Field) bool { return x.Group == f.Group && x.Level > 0 }) {
			continue
		}
		return game.Action{Type: "propose", To: f.Owner, Give: game.Side{Cash: price}, Receive: game.Side{Fields: []int{k}}}, true
	}
	return game.Action{}, false
}
