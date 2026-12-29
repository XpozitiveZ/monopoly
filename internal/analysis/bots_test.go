package analysis

import (
	"math/rand/v2"
	"testing"
	"time"

	"monopoly/internal/game"
)

// No timers can eliminate a stuck participant in this test. Only advance
// virtual time for resolving events, movement, and the timed match limit.
func TestLocalMatches(t *testing.T) {
	for _, mode := range []string{"regular", "speeddie", "timed", "disposition", "rearrange-v3", "retro"} {
		t.Run(mode, func(t *testing.T) {
			for seed := 0; seed < 40; seed++ {
				rng := rand.New(rand.NewPCG(123, uint64(seed)))
				n := 2 + seed%4
				teams := seed%5 == 4 && mode != "disposition" && mode != "rearrange-v3" && mode != "retro"
				if teams {
					n = 4
				}
				if mode == "disposition" {
					n = 3
				}
				now := time.Unix(1, 0)
				g := game.New("bots", make([]game.Player, n), teams, false, seed/4%4, 75, now).Fork(rng.IntN)
				g.Configure(mode, mode, 15)
				for step := 0; g.Phase != "finished"; step++ {
					if step >= 12000 {
						t.Fatalf("stuck: seed=%d phase=%s round=%d", seed, g.Phase, g.Round)
					}
					if g.Automatic() {
						now = *g.NextDeadline()
						g.Expire(now)
						continue
					}
					now = now.Add(time.Second)
					if g.Expire(now) {
						continue
					}
					i := g.Actor()
					action := localAction(g, now, rng)
					if err := g.Apply(i, action, now); err != nil {
						t.Fatalf("seed=%d phase=%s action=%+v: %v", seed, g.Phase, action, err)
					}
					if action.Type == "propose" {
						g.Players[i].LastOfferRound = g.Round
					}
				}
				if g.Winner == nil {
					t.Fatal("no winner")
				}
			}
		})
	}
}
