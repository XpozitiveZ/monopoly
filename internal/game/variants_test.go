package game

import (
	"slices"
	"testing"
	"time"
)

func TestTradeLimitsAndCollateral(t *testing.T) {
	g := table(2, false, true)
	g.Fields[1].Owner = ptr(0)
	act(t, g, 0, Action{Type: "mortgage", Index: 1})
	a := Action{Type: "propose", To: ptr(1), Give: Side{Fields: []int{1}}, Receive: Side{Cash: 601}}
	if g.Apply(0, a, g.Started) == nil {
		t.Fatal("excessive difference")
	}
	a.Receive.Cash = 600
	act(t, g, 0, a)
	act(t, g, 1, Action{Type: "accept", TradeID: g.Deal.ID})
	if !g.Fields[1].Mortgaged || *g.Fields[1].Owner != 1 || g.Fields[1].MortgageTurns != 15 {
		t.Fatal("lost collateral")
	}
	g.ModeID = "retro"
	if g.validSide(1, a.Give) {
		t.Fatal("retro trade")
	}
}
func TestDistributionAndDevelopment(t *testing.T) {
	for range 100 {
		g := table(3, false, true)
		g.Configure("disposition", "", 0)
		var counts [3][3]int
		for _, f := range g.Fields {
			if f.Price == 0 {
				continue
			}
			b := 0
			switch f.Group {
			case "0", "9":
				b = 1
			case "1", "8":
				b = 2
			}
			counts[*f.Owner][b]++
		}
		for i, c := range counts {
			if c[0] != 6 || c[1] != 2 || c[2] < 1 || c[2] > 2 || g.Assets(i) != 25000 || g.Players[i].Balance < 0 {
				t.Fatal(c, g.Players[i])
			}
		}
	}
	g := table(3, false, true)
	g.ModeID = "disposition"
	g.Fields[1].Owner = ptr(0)
	if g.Apply(0, Action{Type: "build", Index: 1}, g.Started) == nil {
		t.Fatal("incomplete group")
	}
	g.Fields[3].Owner = ptr(0)
	for range 3 {
		act(t, g, 0, Action{Type: "build", Index: 1})
	}
	act(t, g, 0, Action{Type: "sell", Index: 1})
	g = restore(t, g)
	if g.Apply(0, Action{Type: "build", Index: 3}, g.Started) == nil {
		t.Fatal("unlimited after sale")
	}
	for range 3 {
		g.finish(g.Started)
	}
	act(t, g, 0, Action{Type: "build", Index: 3})
	if g.Apply(0, Action{Type: "build", Index: 3}, g.Started) == nil {
		t.Fatal("sale flag reset")
	}
}
func TestPortalPriceAndJackpot(t *testing.T) {
	g := New("test", make([]Player, 2), false, true, 3, 75, time.Unix(42, 0))
	g.Players[0].Position = 20
	g.visit(g.Started)
	if g.Portal != nil {
		t.Fatal("early reveal")
	}
	act(t, g, 0, Action{Type: "openPortal"})
	if g.Apply(0, Action{Type: "skipCorner"}, g.Started) == nil {
		t.Fatal("exit after reveal")
	}
	g.Players[0].Balance = 18000
	for range 36 {
		act(t, g, 0, Action{Type: "addDirection"})
	}
	if len(slices.Compact(slices.Sorted(slices.Values(g.Portal)))) != 39 || slices.Contains(g.Portal, 20) || g.Players[0].Balance != 0 || g.Apply(0, Action{Type: "addDirection"}, g.Started) == nil {
		t.Fatal(g.Portal)
	}
	for n := 1; n <= 6; n++ {
		g = table(2, false, true)
		g.Players[0].Position = 20
		g.visit(g.Started)
		g.draw = func(int) int { return 0 }
		if g.Apply(0, Action{Type: "jackpot", Faces: []int{1, 1}}, g.Started) == nil {
			t.Fatal("duplicate")
		}
		act(t, g, 0, Action{Type: "jackpot", Faces: []int{1, 2, 3, 4, 5, 6}[:n]})
		g = restore(t, g)
		g.Expire(*g.Deadline)
		if g.Players[0].Balance != 15000+1000*(7-n) {
			t.Fatal(n)
		}
	}
}
func TestRetroClockAndJail(t *testing.T) {
	for m, want := range map[int]int{44: 17000, 45: 15000, 74: 15000, 75: 13000, 89: 13000, 90: 11000} {
		g := table(2, false, true)
		g.Configure("retro", "", 0)
		g.Players[0].Position = 38
		g.Dice = []int{1, 1}
		g.land(g.Started.Add(time.Duration(m) * time.Minute))
		if m >= 75 {
			act(t, g, 0, Action{Type: "payDebt"})
		}
		if g.Players[0].Balance != want || g.Fields[20].Kind != "park" || g.Fields[12].Kind != "bonus" || g.MortgageLimit() != 0 {
			t.Fatal(m, g.Players[0])
		}
	}
	g := table(2, false, true)
	g.Configure("retro", "", 0)
	g.Players[0].Jail = 1
	g.Players[0].Position = 10
	g.Dice = []int{1, 2}
	g.resolve(g.Started)
	act(t, g, 0, Action{Type: "payDebt"})
	if g.Turn != 1 || g.Players[0].Position != 10 || g.Players[0].Balance != 14500 || g.Players[0].Jail != 0 {
		t.Fatal(g.Players)
	}
}
func TestSpeedChoices(t *testing.T) {
	g := table(2, false, true)
	g.ModeID = "speeddie"
	g.Dice = []int{1, 5, 4}
	g.resolve(g.Started)
	if !slices.Equal(g.Portal, []int{6, 1, 5}) {
		t.Fatal(g.Portal)
	}
	g.Expire(*g.Deadline)
	g.Expire(*g.Deadline)
	if g.Players[0].Position != 6 || g.Phase != "buy" {
		t.Fatal(g)
	}
	g = table(2, false, true)
	g.ModeID = "speeddie"
	g.Doubles = 2
	g.Dice = []int{1, 1, 1}
	g.resolve(g.Started)
	if g.Phase != "speedChoice" || g.Extra {
		t.Fatal("triple counted as double")
	}
	g.Expire(*g.Deadline)
	if g.Turn != 1 || g.Players[0].Position != 0 {
		t.Fatal("triple default")
	}
	g = table(2, false, true)
	g.ModeID = "speeddie"
	g.Dice = []int{1, 2, 6}
	g.resolve(g.Started)
	g.Expire(*g.Deadline)
	act(t, g, 0, Action{Type: "buy"})
	if g.Players[0].Position != 5 || g.Phase != "buy" || g.Express {
		t.Fatal("express")
	}
}
func TestChanceDeck(t *testing.T) {
	if len(chanceCards) < 50 || len(chanceCards) > 100 {
		t.Fatal(len(chanceCards))
	}
	for i := range chanceCards {
		g := table(3, false, true)
		g.Dice = []int{2, 5}
		g.Players[0].Position = 7
		g.draw = func(n int) int { return i % n }
		g.drawChance(g.Started)
		g = restore(t, g)
		g.Expire(*g.Deadline)
		if err := invariants(g); err != nil {
			t.Fatal(i, err)
		}
	}
}
