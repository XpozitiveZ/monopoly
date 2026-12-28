package game

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// Reproduce a failure with the logged seed. Only the test controls dice and card draws.
// Do not force a winner at the safety bound: a long solvent game is not a deadlock.
func TestSimulatedGames(t *testing.T) {
	if testing.Short() {
		t.Skip("long-running simulation")
	}
	for _, mode := range []string{"regular", "speeddie", "disposition", "rearrange-v3", "timed", "retro"} {
		t.Run(mode, func(t *testing.T) {
			runs := 250
			if mode == "regular" {
				runs = 2000
			}
			simulate(t, mode, runs)
		})
	}
}

func simulate(t *testing.T, mode string, runs int) {
	const limit = 10000
	longest := 0
	finished, capped, steps := 0, 0, 0
	phases := map[string]int{}
	for seed := 0; seed < runs; seed++ {
		rng := rand.New(rand.NewPCG(uint64(seed), 73))
		now := time.Unix(100, 0)
		teams := seed%5 == 4
		n := 2 + seed%5
		if teams {
			n = 4
		}
		if mode == "disposition" {
			n, teams = 3, false
		}
		g := New("test", make([]Player, n), teams, seed%3 != 0, seed%4, 30, now)
		g.draw = rng.IntN
		g.Configure(mode, mode, 15)
		for step := 0; step < limit; step++ {
			longest = max(longest, step)
			phases[g.Phase]++
			if err := invariants(g); err != nil {
				t.Fatalf("seed %d step %d %s: %v", seed, step, g.Phase, err)
			}
			if g.Phase == "finished" {
				break
			}
			steps++
			if mode == "timed" && !g.automatic() {
				now = now.Add(5 * time.Second)
			}
			if due := g.NextDeadline(); g.automatic() || due != nil && !now.Before(*due) {
				now = *due
				if !g.Expire(now) {
					t.Fatal("failed automatic transition")
				}
				continue
			}
			i := g.Actor()
			cmd := strategy(g, i, rng)
			if err := g.Apply(i, cmd, now); err != nil {
				t.Fatalf("seed %d step %d phase %s action %+v: %v", seed, step, g.Phase, cmd, err)
			}
		}
		if g.Phase == "finished" {
			finished++
		} else {
			capped++
			t.Errorf("seed %d still in %s at limit", seed, g.Phase)
		}
	}
	t.Logf("%d games; %d transitions; %d winners; %d still solvent at %d transitions; phases: %v", runs, steps, finished, capped, limit, phases)
	t.Logf("longest game: %d transitions", longest)
	required := []string{"roll", "rent", "finished"}
	if mode == "regular" {
		required = append(required, "buy", "auction", "debt", "trade", "roulette", "portal", "chance")
	}
	if mode == "speeddie" {
		required = append(required, "speedChoice")
	}
	for _, phase := range required {
		if phases[phase] == 0 {
			t.Errorf("phase %s not exercised", phase)
		}
	}
}
func strategy(g *State, i int, r *rand.Rand) Action {
	p := g.Players[i]
	switch g.Phase {
	case "roll":
		// Consolidate a group by buying a missing property from another player.
		if r.IntN(3) == 0 {
			for k, f := range g.Fields {
				if f.Owner == nil || *f.Owner == i || f.Mortgaged || p.Balance < f.Price || len(f.Rent) == 0 {
					continue
				}
				owned, total, _, levels := g.count(f)
				if levels > 0 || owned == total {
					continue
				}
				if slices.ContainsFunc(g.Fields, func(x Field) bool { return x.Group == f.Group && x.Owner != nil && *x.Owner == i }) {
					return Action{Type: "propose", To: f.Owner, Give: Side{Cash: f.Price}, Receive: Side{Fields: []int{k}}}
				}
			}
		}
		for k := range g.Fields {
			f := &g.Fields[k]
			if f.Owner == nil || *f.Owner != i {
				continue
			}
			for _, op := range g.Options(i, *f) {
				if op == "build" || op == "redeem" {
					return Action{Type: op, Index: k}
				}
			}
		}
		return Action{Type: "roll"}
	case "trade":
		if r.IntN(4) == 0 {
			return Action{Type: "decline", TradeID: g.Deal.ID}
		}
		return Action{Type: "accept", TradeID: g.Deal.ID}
	case "buy":
		if g.ModeID == "retro" && p.Balance < g.PurchasePrice {
			return Action{Type: "declineBuy"}
		}
		if p.Balance >= g.Fields[p.Position].Price && r.IntN(4) != 0 {
			return Action{Type: "buy"}
		}
		if g.ModeID == "retro" {
			return Action{Type: "declineBuy"}
		}
		return Action{Type: "auction"}
	case "auction":
		if r.IntN(3) == 0 {
			return Action{Type: "pass"}
		}
		return Action{Type: "bid"}
	case "bankruptcy":
		return Action{Type: "surrender"}
	case "rent", "debt":
		if p.Balance >= g.Payment.Fee {
			if g.Phase == "rent" {
				return Action{Type: "payRent"}
			}
			return Action{Type: "payDebt"}
		}
		for k := range g.Fields {
			if g.Fields[k].Owner == nil || *g.Fields[k].Owner != i {
				continue
			}
			if opts := g.Options(i, g.Fields[k]); len(opts) > 0 {
				return Action{Type: opts[0], Index: k}
			}
		}
	case "roulette":
		if p.Balance >= 100 {
			return Action{Type: "spin", Bullets: 1}
		}
		return Action{Type: "skipCorner"}
	case "portalOffer":
		return Action{Type: "openPortal"}
	case "jackpot":
		return Action{Type: "jackpot", Faces: []int{1, 2}}
	case "portal":
		return Action{Type: "jump", Index: g.Portal[r.IntN(len(g.Portal))]}
	case "speedChoice":
		return Action{Type: "jump", Index: g.Portal[r.IntN(len(g.Portal))]}
	}
	return Action{Type: "stuck"}
}
func invariants(g *State) error {
	for i, p := range g.Players {
		if p.Balance < 0 || p.Position < 0 || p.Position >= 40 || p.Jail < 0 || p.Jail > 3 || p.Jail > 0 && p.Position != 10 {
			return fmt.Errorf("invalid player %d: %+v", i, p)
		}
		if !g.Active(i) && p.Balance != 0 {
			return fmt.Errorf("balance after elimination")
		}
	}
	for k := range g.Fields {
		f := &g.Fields[k]
		if f.Owner != nil && (!g.Active(*f.Owner) || f.Price == 0) {
			return fmt.Errorf("invalid owner of %d", k)
		}
		if f.Level < 0 || f.Level > 5 || f.Level > 0 && (f.Owner == nil || f.Mortgaged || f.Cost == 0) {
			return fmt.Errorf("invalid level on %d", k)
		}
		if f.Mortgaged && (f.Owner == nil || f.MortgageTurns <= 0 && g.ModeID != "retro") {
			return fmt.Errorf("invalid mortgage %d", k)
		}
	}
	if g.Phase == "finished" {
		if g.Winner == nil || g.Deadline != nil {
			return fmt.Errorf("invalid finish")
		}
		for i, p := range g.Players {
			if g.Active(i) && p.Team != *g.Winner && (g.EndsAt == nil || !g.Ended.Equal(*g.EndsAt)) {
				return fmt.Errorf("surviving opponents")
			}
		}
		return nil
	}
	if !g.Active(g.Actor()) {
		return fmt.Errorf("inactive actor")
	}
	if (g.Timers || g.automatic()) && g.Deadline == nil {
		return fmt.Errorf("missing deadline")
	}
	if g.Payment != nil && g.Payment.Owner != bank && !g.Active(g.Payment.Owner) {
		return fmt.Errorf("inactive creditor")
	}
	return nil
}
