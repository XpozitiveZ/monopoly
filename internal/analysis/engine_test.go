package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"monopoly/internal/game"
)

var epoch = time.Unix(100, 0).UTC()

func start(mode string, n int, teams bool, corner int) *game.State {
	g := game.New("private", make([]game.Player, n), teams, true, corner, 75, epoch).Fork(rand.New(rand.NewPCG(4, 20)).IntN)
	g.Configure(mode, mode, 15)
	return g
}

func TestAllModes(t *testing.T) {
	for _, tc := range []struct {
		mode      string
		n, corner int
		teams     bool
	}{
		{"regular", 2, 3, false}, {"regular", 4, 1, true}, {"disposition", 3, 2, false}, {"rearrange-v3", 5, 0, false},
		{"speeddie", 4, 3, true}, {"speeddie", 5, 1, false}, {"competitive", 4, 0, false}, {"timed", 4, 2, true}, {"retro", 3, 0, false},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			g := start(tc.mode, tc.n, tc.teams, tc.corner)
			c := Config{Runs: 16, Seed: 100}
			f, err := c.Public(t.Context(), g, epoch)
			if err != nil || f.Completed == 0 || f.Completed+f.Unfinished != c.Runs {
				t.Fatal(f, err)
			}
			if tc.teams && len(f.Teams) != 2 || !tc.teams && len(f.Teams) != tc.n {
				t.Fatal(f)
			}
			sum := 0.
			for _, x := range f.Teams {
				if x.Low < 0 || x.High > 1 || x.Low > x.Share || x.High < x.Share {
					t.Fatal(x)
				}
				sum += x.Share
			}
			if math.Abs(sum-1) > 1e-10 {
				t.Fatal(sum)
			}
		})
	}
}
func TestFork(t *testing.T) {
	g := game.New("secret", make([]game.Player, 2), false, true, 0, 75, epoch)
	owner := 0
	avatar := "private"
	g.Players[0].Name = "private"
	g.Players[0].Avatar = &avatar
	g.Fields[1].Owner = &owner
	g.Built = map[string]bool{"a": true}
	g.Auction = &game.Auction{Leader: &owner, Queue: []int{1}}
	g.Deal = &game.Trade{Give: game.Side{Fields: []int{1}}, Receive: game.Side{Fields: []int{2}}}
	g.Payment = &game.Payment{Fee: 23}
	g.Chance = &game.Chance{Amount: 45}
	g.Portal = []int{3}
	g.Dice = []int{2, 4}
	g.Wheel = &game.WheelResult{Faces: []int{1}}
	g.Messages = []game.Message{{Text: "secret"}}
	before, _ := json.Marshal(g)
	v := g.Fork(func(int) int { return 0 })
	if v.Room != "" || v.Players[0].Name != "" || v.Players[0].Avatar != nil || len(v.Messages) != 0 {
		t.Fatal("personal data")
	}
	v.Players[0].Balance = 1
	*v.Fields[1].Owner = 1
	v.Fields[1].Rent[0] = 1
	v.Fields[5].Fleet[0] = 1
	v.Fields[12].Multipliers[0] = 1
	v.Deal.Give.Fields[0] = 7
	v.Deal.Receive.Fields[0] = 7
	v.Built["a"] = false
	v.Payment.Fee = 1
	v.Chance.Amount = 0
	v.Auction.Queue[0] = 4
	*v.Auction.Leader = 1
	v.Wheel.Faces[0] = 4
	v.Portal[0] = 4
	v.Dice[0] = 4
	*v.Deadline = epoch
	after, _ := json.Marshal(g)
	if !slices.Equal(before, after) {
		t.Fatal("source mutated")
	}
}
func TestParallelReproducibility(t *testing.T) {
	g := start("speeddie", 4, false, 3)
	g.Round = 7
	cfg := Config{Runs: 8, Seed: 10}
	before, _ := json.Marshal(g)
	want, err := cfg.Evaluate(t.Context(), g, epoch)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("parallel", func(t *testing.T) {
		for range 4 {
			t.Run("worker", func(t *testing.T) {
				t.Parallel()
				got, err := cfg.Evaluate(t.Context(), g, epoch)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatal(got, err)
				}
			})
		}
	})
	after, _ := json.Marshal(g)
	if !slices.Equal(before, after) {
		t.Fatal("state changed")
	}
}
func TestRollDistribution(t *testing.T) {
	g := start("regular", 3, false, 0)
	owner := 1
	g.Fields[6].Owner = &owner
	d, err := Rolls(g, epoch)
	if err != nil || d.Outcomes != 36 || d.Direct[7] != 6 || d.Extra != 6 || d.Direct[6] != 5 || d.ExpectedRent != 300./36 {
		t.Fatal(d, err)
	}
	g.ModeID = "speeddie"
	g.Round = 7
	d, err = Rolls(g, epoch)
	if err != nil || d.Outcomes != 216 || len(d.Choices) != 75 || d.Express != 36 || d.Extra != 33 {
		t.Fatal(err, d.Outcomes, len(d.Choices), d.Express, d.Extra)
	}
	sum := d.NoMove + len(d.Choices)
	for _, n := range d.Direct {
		sum += n
	}
	if sum != 216 {
		t.Fatal(sum)
	}
	g.Players[0].Position = 10
	g.Players[0].Jail = 3
	d, err = Rolls(g, epoch)
	if err != nil || d.Outcomes != 36 || d.NoMove != 30 || d.Extra != 0 {
		t.Fatal(d, err)
	}
	g.Players[0].Jail = 0
	g.Doubles = 2
	d, err = Rolls(g, epoch)
	if err != nil || d.NoMove != 33 {
		t.Fatal(err, d.NoMove)
	}
}
func TestBudgetAndDeadline(t *testing.T) {
	c := Config{Runs: 4, MaxSteps: 1}
	g := start("regular", 2, false, 0)
	f, err := c.Evaluate(t.Context(), g, epoch)
	if err != nil || f.Completed != 0 || f.Teams != nil || f.IncompleteFraction != 1 {
		t.Fatal(f, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = c.Evaluate(ctx, g, epoch); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	g = start("timed", 4, true, 0)
	end := epoch.Add(time.Second)
	g.EndsAt = &end
	f, err = c.Evaluate(t.Context(), g, epoch)
	if err != nil || f.Completed != 4 || len(f.Teams) != 2 || f.Teams[0].Share != .5 || f.Teams[1].Share != .5 {
		t.Fatal(f, err)
	}
	g.Payment = &game.Payment{Owner: 2, Fee: 200}
	g.Phase = "rent"
	f, err = c.Evaluate(t.Context(), g, epoch)
	if err != nil || f.Teams[1].Share != 1 {
		t.Fatal(f, err)
	}
}
func TestCompare(t *testing.T) {
	g := start("regular", 2, false, 0)
	g.Phase = "buy"
	g.Players[0].Position = 1
	g.PurchasePrice = 600
	cfg := Config{Runs: 12, Seed: 1}
	actions := []game.Action{{Type: "buy"}, {Type: "auction"}, {Type: "buy"}, {Type: "surrender"}}
	r, err := cfg.Compare(t.Context(), g, epoch, actions)
	if err != nil || len(r.Differences) != 4 {
		t.Fatal(err, r)
	}
	if !reflect.DeepEqual(r.Forecasts[0], r.Forecasts[2]) || *r.Differences[2].StandardError != 0 || r.Forecasts[3].Teams[0].Share != 0 {
		t.Fatal(r)
	}
	actions[1].Type = "jump"
	if _, err := cfg.Compare(t.Context(), g, epoch, actions); !errors.Is(err, game.ErrAction) {
		t.Fatal(err)
	}
	g.Phase = "trade"
	if _, err := cfg.Public(t.Context(), g, epoch); !errors.Is(err, ErrHiddenTrade) {
		t.Fatal("hidden trade")
	}
}
func TestFacts(t *testing.T) {
	g := start("regular", 2, false, 0)
	me, other := 0, 1
	g.Fields[1].Owner = &me
	g.Fields[3].Owner = &other
	g.Fields[5].Owner = &me
	g.Fields[5].Mortgaged = true
	g.Fields[5].MortgageTurns = 4
	g.Payment = &game.Payment{Owner: 1, Fee: 200}
	x := Facts(g)
	if x[0].Assets != 16600 || x[0].Liquidation != 15300 || x[0].Owes != 200 || x[1].Receivable != 200 || !slices.Equal(x[0].BlockedBy, []int{3}) || x[0].Mortgages[0].Turns != 4 {
		t.Fatal(x)
	}
}
func BenchmarkForecast(b *testing.B) {
	g := start("regular", 4, false, 0)
	c := Config{Runs: 128, Seed: 42}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := c.Evaluate(b.Context(), g, epoch); err != nil {
			b.Fatal(err)
		}
	}
}

func TestSnapshotVisibilityAndKey(t *testing.T) {
	g := start("regular", 3, false, 0)
	spectator := View{Seat: -1}
	_, key, err := Snapshot(g, epoch, spectator)
	if err != nil {
		t.Fatal(err)
	}
	g.Messages = []game.Message{{Text: "private"}}
	g.Version++
	g.Players[0].Connected = false
	v, again, err := Snapshot(g, epoch.Add(time.Second), spectator)
	if err != nil || key != again || len(v.Messages) != 0 {
		t.Fatal("chat changed the position")
	}
	g.Players[0].Balance++
	if _, next, _ := Snapshot(g, epoch, spectator); key == next {
		t.Fatal("balance not in key")
	}
	g.Phase = "trade"
	g.Deal = &game.Trade{From: 0, To: 1}
	for _, view := range []View{spectator, {Seat: 2}} {
		if v, _, err := Snapshot(g, epoch, view); v != nil || !errors.Is(err, ErrHiddenTrade) {
			t.Fatal(view, err)
		}
	}
	for _, view := range []View{{Seat: 0}, {Seat: 1}, {Seat: -1, Replay: true}} {
		if v, _, err := Snapshot(g, epoch, view); err != nil || v.Deal == nil {
			t.Fatal(view, err)
		}
	}
}

func TestBankruptcyAndEliminated(t *testing.T) {
	g := start("regular", 2, false, 0)
	g.Payment = &game.Payment{Fee: 20000, Owner: 1}
	g.Phase = "bankruptcy"
	cfg := Config{Runs: 8}
	f, err := cfg.Evaluate(t.Context(), g, epoch)
	if err != nil || f.BankruptcyRisk[0] != 1 || f.Teams[1].Share != 1 {
		t.Fatal(f, err)
	}
	g.Eliminate(0, "bankrupt", epoch)
	f, err = cfg.Evaluate(t.Context(), g, epoch)
	if err != nil || f.Teams[0].High != 0 || f.Teams[1].Low != 1 {
		t.Fatal(f, err)
	}
}
