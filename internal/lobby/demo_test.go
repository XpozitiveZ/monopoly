//go:build demo

package lobby

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	rng "math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"

	"monopoly/internal/accounts"
	"monopoly/internal/game"
)

// Local, opt-in fixtures. A normal test run never connects to the development DB.
func demoDB(t *testing.T) (*sql.Tx, context.Context) {
	t.Helper()
	dsn := os.Getenv("DEMO_DATABASE_URL")
	if dsn == "" {
		t.Skip("set DEMO_DATABASE_URL for local fixtures")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	return tx, t.Context()
}

func TestSeedAccounts(t *testing.T) {
	tx, ctx := demoDB(t)
	for n := 1; n <= 4; n++ {
		if err := accounts.DemoAccount(ctx, tx, n); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

type demoMatch struct {
	mode   string
	corner int
	teams  bool
	seed   uint64
}

var demoSchedule = []demoMatch{
	{"regular", 0, false, 1}, {"regular", 2, true, 2}, {"regular", 1, false, 3}, {"speeddie", 3, false, 4},
	{"rearrange-v3", 2, false, 5}, {"timed", 1, false, 6}, {"competitive", 0, false, 7},
	{"speeddie", 3, true, 8}, {"regular", 2, false, 9}, {"rearrange-v3", 3, false, 10},
}

type demoBot struct {
	random    *rng.Rand
	proposals int
	managed   bool
	offered   bool
}

func (b *demoBot) decide(g *game.State) (int, game.Action) {
	i := g.Actor()
	p := g.Players[i]
	choose := func(kind string) (int, game.Action) { return i, game.Action{Type: kind} }
	switch g.Phase {
	case "roll":
		if p.Jail > 0 && p.Balance >= 1500 && b.random.IntN(2) == 0 {
			return choose("release")
		}
		// Consolidate a group by offering money for another player's company.
		if !b.offered && p.Balance > 1600 {
			b.offered = true
			for k, f := range g.Fields {
				if f.Owner == nil || *f.Owner == i || f.Mortgaged || f.Level != 0 || f.Price > p.Balance-500 {
					continue
				}
				own, built := false, false
				for _, other := range g.Fields {
					if other.Group != f.Group {
						continue
					}
					own = own || other.Owner != nil && *other.Owner == i
					built = built || other.Level > 0
				}
				if !own || built {
					continue
				}
				b.proposals++
				return i, game.Action{Type: "propose", To: f.Owner, Give: game.Side{Cash: f.Price + 200}, Receive: game.Side{Fields: []int{k}}}
			}
		}
		for k, f := range g.Fields {
			opts := g.Options(i, f)
			if slices.Contains(opts, "build") && p.Balance >= f.Cost+300 {
				return i, game.Action{Type: "build", Index: k}
			}
			if slices.Contains(opts, "redeem") && p.Balance >= f.Redeem+1200 {
				return i, game.Action{Type: "redeem", Index: k}
			}
			if !b.managed && p.Balance < 2000 && slices.Contains(opts, "mortgage") && b.random.IntN(6) == 0 {
				b.managed = true
				return i, game.Action{Type: "mortgage", Index: k}
			}
		}
		b.offered, b.managed = false, false
		return choose("roll")
	case "trade":
		kind := "accept"
		switch b.proposals % 5 {
		case 1:
			kind = "decline"
		case 2:
			kind = "cancelTrade"
			i = g.Deal.From
		}
		return i, game.Action{Type: kind, TradeID: g.Deal.ID}
	case "buy":
		if p.Balance >= g.Fields[p.Position].Price && b.random.IntN(4) > 0 {
			return choose("buy")
		}
		return choose("auction")
	case "auction":
		if b.random.IntN(3) == 0 || g.Auction.Price > g.Fields[g.Auction.Index].Price+500 {
			return choose("pass")
		}
		return choose("bid")
	case "rent", "debt":
		if p.Balance >= g.Payment.Fee {
			if g.Phase == "rent" {
				return choose("payRent")
			}
			return choose("payDebt")
		}
		for k, f := range g.Fields {
			if opts := g.Options(i, f); len(opts) > 0 {
				return i, game.Action{Type: opts[0], Index: k}
			}
		}
	case "chance":
		return choose("dismissChance")
	case "wheelResult":
		return choose("dismissWheel")
	case "roulette":
		if p.Balance < 100 || b.random.IntN(4) == 0 {
			return choose("skipCorner")
		}
		return i, game.Action{Type: "spin", Color: []string{"black", "red"}[b.random.IntN(2)], Stake: min(500, p.Balance/100*100)}
	case "portal", "speedChoice":
		if b.random.IntN(5) == 0 {
			return choose("skipCorner")
		}
		return i, game.Action{Type: "jump", Index: g.Portal[b.random.IntN(len(g.Portal))]}
	}
	return choose("automatic")
}

func TestSeedGames(t *testing.T) {
	tx, ctx := demoDB(t)
	users := make([]game.Player, 4)
	for i := range users {
		p := &users[i]
		if err := tx.QueryRowContext(ctx, "SELECT id,nick,avatar FROM account_cards WHERE nick_key=$1", fmt.Sprintf("demo%d", i+1)).Scan(&p.ID, &p.Name, &p.Avatar); err != nil {
			t.Fatal(err)
		}
	}
	counts := map[string]int{}
	for n, spec := range demoSchedule {
		id := rand.Text()
		now := time.Now().UTC().Truncate(time.Second).Add(-time.Duration(len(demoSchedule)-n) * 2 * time.Hour)
		people := slices.Clone(users)
		people = append(people[n%4:], people[:n%4]...)
		s := Settings{ModeID: spec.mode, Players: 4, Teams: spec.teams, Timers: true, TurnSeconds: 90, Corner: spec.corner}
		if spec.mode == "timed" {
			s.Minutes = 15
		}
		if spec.mode == "competitive" {
			s.TurnSeconds = game.DefaultTurnSeconds
		}
		if err := s.validate(); err != nil && spec.mode != "competitive" {
			t.Fatal(err)
		}
		g := game.New(id, people, s.Teams, true, s.Corner, s.TurnSeconds, now)
		g.DemoSeed(spec.seed)
		g.Configure(s.ModeID, modes[s.ModeID].title, s.Minutes)
		b := demoBot{random: rng.New(rng.NewPCG(spec.seed, 42))}
		if _, err := tx.ExecContext(ctx, "INSERT INTO rooms(id,owner_id,settings,status,created_at) VALUES($1,$2,$3,'finished',$4)", id, people[0].ID, encode(s), now); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO games(room_id,state,version) VALUES($1,$2,1)", id, encode(g)); err != nil {
			t.Fatal(err)
		}
		if err := capture(ctx, tx, g, nil, "start", now); err != nil {
			t.Fatal(err)
		}
		// Choose a spectator of the current turn for the short connection loss.
		offline := -1
		for step := 0; g.Phase != "finished"; step++ {
			if step >= 3000 {
				t.Fatal("simulation exceeded step limit", n)
			}
			var actor *int
			action := "automatic"
			if g.Phase == "bankruptcy" {
				// Confirmation should not consume a random draw or a scripted turn.
				i := g.Turn
				actor = &i
				action = "surrender"
				if g.EndsAt == nil {
					now = now.Add(2 * time.Second)
				}
				if err := g.Apply(i, game.Action{Type: action}, now); err != nil {
					t.Fatal(err)
				}
				step--
			} else if step == 12 {
				offline = (g.Actor() + 2) % len(g.Players)
				g.Connect(offline, false, now)
				counts["offline"]++
				t.Logf("%s disconnect at version %d", id, g.Version+1)
			} else if offline >= 0 && (step >= 17 || g.Actor() == offline) {
				g.Connect(offline, true, now)
				offline = -1
			} else if n == 8 && step == 95 && g.Active(2) {
				i := 2
				actor = &i
				action = "surrender"
				if err := g.Apply(i, game.Action{Type: action}, now); err != nil {
					t.Fatal(err)
				}
			} else {
				i, a := b.decide(g)
				next := now.Add(time.Duration(1+b.random.IntN(4)) * time.Second)
				if due := g.NextDeadline(); due != nil && (a.Type == "automatic" || !due.After(next)) {
					now = *due
					if !g.Expire(now) {
						t.Fatal("expected expiry", n, g.Phase)
					}
				} else {
					now = next
					action = a.Type
					actor = &i
					if err := g.Apply(i, a, now); err != nil {
						t.Fatalf("game %d step %d %s %s: %v", n, step, g.Phase, a.Type, err)
					}
					if action == "build" && g.Fields[a.Index].Level == 5 {
						counts["hotel"]++
					}
				}
			}
			if actor != nil && !g.Players[*actor].Connected {
				t.Fatal("offline player acted", n, step)
			}
			counts[action]++
			g.Version++
			g.UpdatePeaks()
			if err := record(ctx, tx, g, actor, action, now); err != nil {
				t.Fatal(err)
			}
		}
		if now.Sub(g.Started) >= 2*time.Hour {
			t.Fatal("games overlap")
		}
		if _, err := tx.ExecContext(ctx, "UPDATE games SET state=$2,version=$3 WHERE room_id=$1", id, encode(g), g.Version); err != nil {
			t.Fatal(err)
		}
		t.Log(n+1, spec.mode, g.Round, g.Version, now.Sub(g.Started))
	}
	t.Log(counts)
	for _, kind := range []string{"roll", "surrender", "release", "dismissChance", "jump", "skipCorner", "spin", "dismissWheel", "buy", "payRent", "payDebt", "auction", "bid", "pass", "build", "sell", "mortgage", "redeem", "propose", "accept", "decline", "cancelTrade", "hotel", "offline"} {
		if counts[kind] == 0 {
			t.Errorf("missing %s", kind)
		}
	}
	if !t.Failed() {
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
}
