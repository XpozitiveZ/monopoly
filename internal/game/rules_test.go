package game

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func restore(t *testing.T, g *State) *State {
	t.Helper()
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err = json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	return &state
}

func TestEvenBuildingAndSelling(t *testing.T) {
	g := table(2, false, true)
	g.Fields[1].Owner = ptr(0)
	g.Fields[3].Owner = ptr(0)
	act(t, g, 0, Action{Type: "build", Index: 1})
	for _, a := range []Action{{Type: "build", Index: 1}, {Type: "mortgage", Index: 3}, {Type: "propose", To: ptr(1), Give: Side{Fields: []int{3}}}} {
		if g.Apply(0, a, g.Started) == nil {
			t.Fatalf("allowed %+v", a)
		}
	}
	if g.Apply(0, Action{Type: "build", Index: 3}, g.Started) == nil {
		t.Fatal("second build in group")
	}
	g.finish(g.Started)
	g.finish(g.Started)
	act(t, g, 0, Action{Type: "build", Index: 3})
	g.finish(g.Started)
	g.finish(g.Started)
	act(t, g, 0, Action{Type: "build", Index: 3})
	if g.Apply(0, Action{Type: "sell", Index: 1}, g.Started) == nil {
		t.Fatal("sold below group minimum")
	}
	act(t, g, 0, Action{Type: "sell", Index: 3})
	if g.Players[0].Balance != 14000 {
		t.Fatal("sale must refund full cost")
	}
}

func TestMortgageWindow(t *testing.T) {
	g := table(2, false, true)
	for _, i := range []int{1, 3} {
		g.Fields[i].Owner = ptr(0)
		act(t, g, 0, Action{Type: "mortgage", Index: i})
	}
	for n := 0; n < MortgageTerm; n++ {
		g.Extra = true
		g.finish(g.Started)
		g.finish(g.Started)
		g.finish(g.Started)
	}
	g = restore(t, g)
	if g.Fields[1].MortgageTurns != 1 {
		t.Fatal("incorrect mortgage deadline")
	}
	act(t, g, 0, Action{Type: "redeem", Index: 1})
	g.finish(g.Started)
	if g.Fields[1].Owner == nil || g.Fields[1].Mortgaged || g.Fields[3].Owner != nil || g.Fields[3].Mortgaged {
		t.Fatal("wrong field released")
	}
}

func TestNewBuildAllowanceOnDouble(t *testing.T) {
	g := table(2, false, true)
	for _, k := range []int{1, 3, 6, 8, 9, 5} {
		g.Fields[k].Owner = ptr(0)
	}
	act(t, g, 0, Action{Type: "mortgage", Index: 5})
	act(t, g, 0, Action{Type: "build", Index: 1})
	act(t, g, 0, Action{Type: "build", Index: 6})
	if g.Apply(0, Action{Type: "build", Index: 3}, g.Started) == nil {
		t.Fatal("two builds before one roll")
	}
	g.draw = func(int) int { return 1 }
	act(t, g, 0, Action{Type: "roll"})
	g.Expire(*g.Deadline)
	g.Expire(*g.Deadline)
	if g.Phase != "debt" || g.Players[0].Balance != 15000 {
		t.Fatal("tax paid without confirmation")
	}
	g = restore(t, g)
	act(t, g, 0, Action{Type: "payDebt"})
	if g.Turn != 0 || g.Round != 1 || g.Fields[5].MortgageTurns != MortgageTerm {
		t.Fatal("double advanced turn")
	}
	act(t, g, 0, Action{Type: "build", Index: 3})
	act(t, g, 0, Action{Type: "build", Index: 8})
}

func TestOnlyActorCanDismissAndPay(t *testing.T) {
	g := table(2, false, false)
	g.draw = func(int) int { return 1 }
	g.drawChance(g.Started)
	if g.Apply(1, Action{Type: "dismissChance"}, g.Started) == nil || g.Chance == nil {
		t.Fatal("other player dismissed chance")
	}
	act(t, g, 0, Action{Type: "dismissChance"})
	if g.Phase != "debt" || g.Payment.Fee != 300 || g.Players[0].Balance != 15000 || g.Deadline != nil {
		t.Fatal("expected manual payment")
	}
	if g.Apply(1, Action{Type: "payDebt"}, g.Started) == nil {
		t.Fatal("other player paid")
	}
	act(t, g, 0, Action{Type: "payDebt"})
	if g.Players[0].Balance != 14700 || g.Apply(0, Action{Type: "payDebt"}, g.Started) == nil {
		t.Fatal("incorrect settlement")
	}
	g.Players[1].Position = 20
	g.visit(g.Started)
	act(t, g, 1, Action{Type: "jackpot", Faces: []int{2}})
	if g.Apply(0, Action{Type: "dismissWheel"}, g.Started) == nil || g.Wheel == nil {
		t.Fatal("other player dismissed jackpot")
	}
	act(t, g, 1, Action{Type: "dismissWheel"})
	if g.Wheel != nil || g.Turn != 0 {
		t.Fatal("result not dismissed")
	}
}

func TestBankruptcyConfirmation(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		g := table(3, false, true)
		g.Players[0].Balance = 320
		g.Players[0].Position = 37
		g.Fields[1].Owner = ptr(0)
		g.Fields[1].Level = 2
		g.Fields[3].Owner = ptr(0)
		g.Fields[3].Mortgaged = true
		available := 320 + g.Fields[1].Mortgage + 2*g.Fields[1].Cost
		g.invoice(Payment{Owner: 1, Name: "Novotel", Fee: 14000}, g.Started)
		g = restore(t, g)
		if g.Phase != "bankruptcy" || !g.Active(0) || g.Players[0].Position != 37 || g.Payment.Available != available || g.Players[1].Balance != 15000 || g.Deadline.Sub(g.Started) != DefaultTurnSeconds*time.Second {
			t.Fatal("invalid pending bankruptcy", g.Payment, g.Players)
		}
		if !slices.Equal(g.Allowed(0), []string{"surrender"}) || len(g.Options(0, g.Fields[1])) != 0 || g.Expire(g.Deadline.Add(-time.Millisecond)) {
			t.Fatal("unexpected action or early elimination")
		}
		if timeout {
			g.Expire(*g.Deadline)
		} else {
			act(t, g, 0, Action{Type: "surrender"})
		}
		if g.Players[0].Status != "bankrupt" || g.Players[1].Balance != 29000 || g.Turn != 1 || g.Payment != nil || g.Fields[1].Owner != nil || g.Fields[3].Owner != nil {
			t.Fatal("incorrect settlement", g.Players)
		}
	}
}

func TestBankruptcyWithoutTimers(t *testing.T) {
	g := table(2, false, false)
	g.Players[0].Balance = 0
	g.chargeBank(1000, "tax", "tax", g.Started)
	if g.Phase != "bankruptcy" || g.Deadline != nil {
		t.Fatal("unexpected timer")
	}
	g.Connect(0, false, g.Started)
	g.Expire(*g.Deadline)
	if g.Phase != "finished" || !g.Won(1) || g.Players[1].Balance != 15000 {
		t.Fatal("bank settlement")
	}
}

func TestBankDebt(t *testing.T) {
	for _, reason := range []string{"tax", "chance", "jail"} {
		g := table(2, false, true)
		g.Fields[39].Owner = ptr(0)
		g.Players[0].Balance = 0
		g.Dice = []int{2, 3}
		switch reason {
		case "tax":
			g.Players[0].Position = 4
			g.visit(g.Started)
		case "chance":
			g.draw = func(int) int { return 1 }
			g.drawChance(g.Started)
			g.Expire(*g.Deadline)
		case "jail":
			g.Players[0].Jail = 1
			g.Players[0].Position = 10
			g.resolve(g.Started)
		}
		g = restore(t, g)
		if g.Phase != "debt" || g.Payment.Reason != reason || g.Players[0].Balance != 0 {
			t.Fatal(reason, g.Phase)
		}
		if g.Apply(0, Action{Type: "payDebt"}, g.Started) == nil {
			t.Fatal("allowed negative balance")
		}
		act(t, g, 0, Action{Type: "mortgage", Index: 39})
		fee := g.Payment.Fee
		act(t, g, 0, Action{Type: "payDebt"})
		if g.Players[0].Balance != 2000-fee || g.Payment != nil {
			t.Fatal("incorrect bank payment")
		}
		if reason == "jail" {
			if g.Phase != "moving" {
				t.Fatal("lost jail roll")
			}
			g.Expire(*g.Deadline)
			if g.Players[0].Position != 15 {
				t.Fatal("wrong jail destination")
			}
		} else if g.Turn != 1 {
			t.Fatal("bank payment did not advance turn")
		}
	}
}

func TestTradeCancellation(t *testing.T) {
	g := table(3, false, true)
	before := *g.Deadline
	now := g.Started.Add(time.Second * 12)
	propose := Action{Type: "propose", To: ptr(1), Give: Side{Cash: 300}, Receive: Side{Cash: 200}}
	if err := g.Apply(0, propose, now); err != nil {
		t.Fatal(err)
	}
	cancel := Action{Type: "cancelTrade", TradeID: g.Deal.ID}
	if g.Apply(1, cancel, now) == nil {
		t.Fatal("other party cancelled as sender")
	}
	if err := g.Apply(0, cancel, now.Add(time.Second*4)); err != nil {
		t.Fatal(err)
	}
	if !g.Deadline.Equal(before.Add(4*time.Second)) || g.Players[0].Balance != 15000 {
		t.Fatal("trade reset turn clock or moved money")
	}
	if err := g.Apply(0, propose, now.Add(6*time.Second)); err != nil {
		t.Fatal(err)
	}
	if g.Apply(0, cancel, now.Add(7*time.Second)) == nil {
		t.Fatal("stale trade command accepted")
	}
	g.Expire(*g.Deadline)
	if g.Deal != nil || g.Phase != "roll" || g.Turn != 0 {
		t.Fatal("trade timeout")
	}
}

func TestAuctionDepartures(t *testing.T) {
	for _, leaving := range []int{0, 1, 2} {
		g := table(4, false, true)
		g.Players[0].Position = 3
		g.visit(g.Started)
		act(t, g, 0, Action{Type: "auction"})
		act(t, g, 1, Action{Type: "bid"})
		act(t, g, leaving, Action{Type: "surrender"})
		if g.Auction == nil || g.Actor() == leaving {
			t.Fatal("cancelled auction or invalid participant")
		}
		if leaving == 1 {
			if g.Auction.Leader != nil || g.Auction.Price != 600 {
				t.Fatal("lost opening price")
			}
			act(t, g, 2, Action{Type: "bid"})
		}
		for g.Auction != nil {
			g.Expire(*g.Deadline)
		}
		winner := 1
		if leaving == 1 {
			winner = 2
		}
		if g.Fields[3].Owner == nil || *g.Fields[3].Owner != winner || g.Players[winner].Balance != 14400 {
			t.Fatal("incorrect auction settlement")
		}
	}
}

func TestPortalAndRoulette(t *testing.T) {
	g := New("test", make([]Player, 2), false, true, 3, 75, time.Unix(42, 0))
	g.draw = func(int) int { return 0 }
	g.Players[0].Position = 20
	g.visit(g.Started)
	act(t, g, 0, Action{Type: "openPortal"})
	g = restore(t, g)
	if len(g.Portal) != 3 || len(slices.Compact(slices.Sorted(slices.Values(g.Portal)))) != 3 {
		t.Fatal("invalid options")
	}
	if g.Apply(0, Action{Type: "jump", Index: 20}, g.Started) == nil {
		t.Fatal("jump to unoffered field")
	}
	act(t, g, 0, Action{Type: "jump", Index: g.Portal[1]})
	if g.Phase != "buy" || g.Portal != nil || g.Players[0].Balance != 15000 {
		t.Fatal("portal paid start or skipped purchase")
	}
	for _, number := range []int{0, 1, 2} {
		g = New("test", make([]Player, 2), false, true, 1, 75, time.Unix(42, 0))
		g.Players[0].Position = 20
		g.visit(g.Started)
		g.draw = func(int) int { return number }
		for _, stake := range []int{-100, 0, 101, 1100} {
			if g.Apply(0, Action{Type: "spin", Bullets: stake}, g.Started) == nil {
				t.Fatal(stake)
			}
		}
		act(t, g, 0, Action{Type: "spin", Bullets: 1})
		g = restore(t, g)
		if g.Wheel.Number != number+1 {
			t.Fatal("result not persisted")
		}
		g.Expire(*g.Deadline)
		expected := 16000
		if number == 0 {
			expected = 0
		}
		if g.Players[0].Balance != expected {
			t.Fatal("wrong payout")
		}
	}
}

func TestAllies(t *testing.T) {
	g := table(4, true, true)
	g.Fields[1].Owner = ptr(0)
	g.Fields[3].Owner = ptr(1)
	if g.Rate(g.Fields[1]) != 20 {
		t.Fatal("allied properties treated as monopoly")
	}
	g.Players[0].Position = 3
	g.visit(g.Started)
	if g.Payment != nil || g.Turn != 1 {
		t.Fatal("charged allied player")
	}
	act(t, g, 1, Action{Type: "propose", To: ptr(0), Give: Side{Fields: []int{3}}, Receive: Side{Cash: 600}})
	act(t, g, 0, Action{Type: "accept", TradeID: g.Deal.ID})
	if g.Rate(g.Fields[1]) != 40 {
		t.Fatal("allied transfer did not complete group")
	}
}

func TestModeSnapshots(t *testing.T) {
	g := table(3, false, true)
	g.Configure("disposition", "Расклад", 0)
	counts := [3]int{}
	for _, f := range g.Fields {
		if f.Kind == "property" {
			counts[*f.Owner]++
		}
	}
	slices.Sort(counts[:])
	slices.Reverse(counts[:])
	if counts != [3]int{10, 9, 9} {
		t.Fatal(counts)
	}
	g = table(2, false, true)
	g.draw = func(int) int { return 0 }
	g.Configure("rearrange-v3", "Перестановка", 0)
	if g.Fields[1].Name == "Chanel" || g.Fields[10].Kind != "jail" {
		t.Fatal("shuffle")
	}
	for i, f := range g.Fields {
		if f.Index != i {
			t.Fatal(i)
		}
	}
	g.Fields[1].Owner = ptr(0)
	act(t, g, 0, Action{Type: "mortgage", Index: 1})
	if err := g.Apply(0, Action{Type: "build", Index: 1}, g.Started); err == nil {
		t.Fatal("building on a mortgaged company")
	}
	act(t, g, 0, Action{Type: "redeem", Index: 1})
	act(t, g, 0, Action{Type: "build", Index: 1})
	g = table(2, false, true)
	g.Round = 7
	g.Configure("speeddie", "Быстрая игра", 0)
	g.draw = func(int) int { return 2 }
	act(t, g, 0, Action{Type: "roll"})
	g.Expire(*g.Deadline)
	if g.Phase != "speedChoice" || len(g.Portal) != 40 {
		t.Fatal(g.Phase, len(g.Portal))
	}
	act(t, g, 0, Action{Type: "jump", Index: 39})
	if g.Phase != "buy" {
		t.Fatal(g.Phase)
	}
	g = table(4, true, false)
	g.Configure("timed", "На время", 15)
	g.Fields[39].Owner = ptr(3)
	g = restore(t, g)
	if g.Expire(g.Started.Add(14*time.Minute)) || !g.Expire(g.Started.Add(15*time.Minute)) || !g.Won(1) || g.Won(0) {
		t.Fatal("capital winner")
	}
}
