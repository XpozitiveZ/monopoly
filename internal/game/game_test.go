package game

import (
	"encoding/json"
	"testing"
	"time"
)

func table(n int, teams, timers bool) *State {
	p := make([]Player, n)
	for i := range p {
		p[i].ID = int64(i + 1)
	}
	return New("test", p, teams, timers, 2, DefaultTurnSeconds, time.Unix(100, 0))
}

func TestTurnSeconds(t *testing.T) {
	now := time.Unix(100, 0)
	for _, seconds := range []int{15, 30, 45, 60, 75, 90} {
		g := New("test", make([]Player, 2), false, true, 0, seconds, now)
		want := time.Duration(seconds) * time.Second
		if g.Deadline.Sub(now) != want {
			t.Fatal("roll", seconds)
		}
		g.Dice = []int{1, 2}
		g.land(now)
		if g.Phase != "buy" || g.Deadline.Sub(now) != want {
			t.Fatal("buy", seconds)
		}
		act(t, g, 0, Action{Type: "buy"})
		g.land(now)
		if g.Phase != "rent" || g.Deadline.Sub(now) != want {
			t.Fatal("rent", seconds)
		}
	}
	g := New("test", make([]Player, 2), false, false, 0, 15, now)
	g.Connect(0, false, now)
	if g.Deadline.Sub(now) != 75*time.Second {
		t.Fatal("disconnect grace period")
	}
}
func ptr(i int) *int { return &i }
func act(t *testing.T, g *State, i int, a Action) {
	t.Helper()
	if err := g.Apply(i, a, g.Started); err != nil {
		t.Fatalf("%s: %v", a.Type, err)
	}
}
func TestDoublesAndJail(t *testing.T) {
	g := table(2, false, true)
	for range 3 {
		act(t, g, 0, Action{Type: "roll"})
		g.Dice = []int{2, 2}
		g.Players[0].Position = 0
		g.Expire(*g.Deadline)
		if g.Phase == "moving" {
			g.Expire(*g.Deadline)
			if g.Phase != "debt" {
				t.Fatal("missing tax confirmation")
			}
			act(t, g, 0, Action{Type: "payDebt"})
		}
	}
	if g.Turn != 1 || g.Players[0].Position != 10 || g.Players[0].Jail != 3 || g.Players[0].Balance != 11000 {
		t.Fatal(g.Players)
	}
}
func TestDebtAndElimination(t *testing.T) {
	for _, balance := range []int{1, 15000} {
		g := table(3, false, true)
		g.Fields[3].Owner = ptr(1)
		g.Fields[3].Level = 5
		g.Fields[1].Owner = ptr(0)
		g.Players[0].Balance = balance
		g.Dice = []int{1, 2}
		g.land(g.Started)
		if balance > 1 {
			act(t, g, 0, Action{Type: "surrender"})
		}
		g.Eliminate(0, "timeout", g.Started)
		if g.Turn != 1 || g.Active(0) || g.Fields[1].Owner != nil || g.Players[1].Balance != 19500 {
			t.Fatal(g.Players)
		}
	}
}
func TestClockAndTeams(t *testing.T) {
	g := table(4, true, false)
	start := g.Started
	g.Connect(0, false, start)
	g.Connect(0, true, start.Add(60*time.Second))
	if g.Deadline != nil {
		t.Fatal("timer still running")
	}
	g.Connect(0, false, start.Add(time.Minute*5))
	data, _ := json.Marshal(g)
	var restored State
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.Expire(start.Add(314*time.Second)) || !restored.Expire(start.Add(315*time.Second)) {
		t.Fatal("lost remaining time")
	}
	if restored.Turn != 1 || restored.Phase == "finished" {
		t.Fatal(restored.Turn)
	}
	act(t, &restored, 1, Action{Type: "surrender"})
	if restored.Phase != "finished" || *restored.Winner != 1 {
		t.Fatal("team did not win")
	}
}
func TestTradeAuctionAndRent(t *testing.T) {
	g := table(3, false, true)
	g.Fields[1].Owner = ptr(0)
	g.Fields[3].Owner = ptr(1)
	act(t, g, 0, Action{Type: "propose", To: ptr(1), Give: Side{Cash: 600}, Receive: Side{Fields: []int{3}}})
	if g.Apply(2, Action{Type: "accept", TradeID: g.Deal.ID}, g.Started) == nil {
		t.Fatal("unrelated party accepted")
	}
	act(t, g, 1, Action{Type: "accept", TradeID: g.Deal.ID})
	if g.Rate(g.Fields[3]) != 80 {
		t.Fatal("monopoly")
	}
	for range 5 {
		for range len(g.Players) {
			g.finish(g.Started)
		}
		act(t, g, 0, Action{Type: "build", Index: 3})
		for range len(g.Players) {
			g.finish(g.Started)
		}
		act(t, g, 0, Action{Type: "build", Index: 1})
	}
	if g.Rate(g.Fields[3]) != 4500 {
		t.Fatal("hotel")
	}
	for range 5 {
		act(t, g, 0, Action{Type: "sell", Index: 3})
		act(t, g, 0, Action{Type: "sell", Index: 1})
	}
	act(t, g, 0, Action{Type: "mortgage", Index: 3})
	if g.Rate(g.Fields[3]) != 0 {
		t.Fatal("mortgage")
	}
	act(t, g, 0, Action{Type: "redeem", Index: 3})
	g.Dice = []int{2, 3}
	g.land(g.Started)
	act(t, g, 0, Action{Type: "auction"})
	act(t, g, 1, Action{Type: "bid"})
	g.Expire(*g.Deadline)
	if *g.Fields[5].Owner != 1 || g.Turn != 1 {
		t.Fatal("auction not settled")
	}
}

func TestRentCanOnlyBePaidOnceAfterLiquidation(t *testing.T) {
	g := table(3, false, true)
	g.Fields[12].Owner = ptr(1)
	g.Fields[28].Owner = ptr(1)
	g.Fields[39].Owner = ptr(0)
	g.Players[0].Position = 7
	g.Players[0].Balance = 100
	g.Dice = []int{2, 3}
	g.land(g.Started)
	if g.Payment == nil || g.Payment.Fee != 1250 {
		t.Fatal("dice rent", g.Payment)
	}
	pay := Action{Type: "payRent"}
	if g.Apply(0, pay, g.Started) == nil {
		t.Fatal("allowed negative balance")
	}
	act(t, g, 0, Action{Type: "mortgage", Index: 39})
	act(t, g, 0, pay)
	if g.Apply(0, pay, g.Started) == nil || g.Players[1].Balance != 16250 || g.Players[0].Balance != 850 || g.Turn != 1 {
		t.Fatal("incorrect settlement", g.Players)
	}
}

func TestRestoredChanceAndTimeout(t *testing.T) {
	g := table(3, false, true)
	g.draw = func(int) int { return 0 }
	g.Dice = []int{3, 4}
	g.land(g.Started)
	if g.Phase != "chance" {
		t.Fatal(g.Phase)
	}
	balance := g.Players[0].Balance
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	var restored State
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	now := *restored.Deadline
	if !restored.Expire(now) || restored.Expire(now) || restored.Turn != 1 || restored.Players[0].Balance != balance+500 {
		t.Fatal("chance applied twice")
	}
	restored.Expire(*restored.Deadline)
	if restored.Players[1].Status != "timeout" || restored.Turn != 2 {
		t.Fatal(restored.Players)
	}
}
