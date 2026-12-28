// Command analyze runs entirely offline. Input is a trusted full server state,
// not a partial replay frame or a redacted spectator projection.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"time"

	"monopoly/internal/analysis"
	"monopoly/internal/game"
)

func main() {
	log.SetFlags(0)
	var cfg analysis.Config
	flag.IntVar(&cfg.Runs, "runs", 128, "scenarios per decision")
	flag.IntVar(&cfg.MaxSteps, "steps", 10000, "maximum transitions per game")
	flag.Uint64Var(&cfg.Seed, "seed", 42, "simulation seed")
	input := flag.Bool("stdin", false, "read {state,at,actions?} from stdin; at is RFC3339")
	mode := flag.String("mode", "regular", "demo mode")
	players := flag.Int("players", 4, "demo seats (2-5)")
	teams := flag.Bool("teams", false, "demo 2x2")
	timeout := flag.Duration("timeout", 30*time.Second, "wall clock budget")
	flag.Parse()
	var req struct {
		State   *game.State
		At      time.Time
		Actions []game.Action
	}
	if *input {
		if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
			log.Fatal(err)
		}
	} else {
		switch *mode {
		case "regular", "speeddie", "timed", "competitive", "rearrange-v3", "disposition", "retro":
		default:
			log.Fatal("unknown mode")
		}
		if *players < 2 || *players > 5 || *teams && *players != 4 || *mode == "disposition" && *players != 3 || *mode == "competitive" && (*players != 4 || *teams) || *teams && (*mode == "retro" || *mode == "rearrange-v3") {
			log.Fatal("invalid seats for mode")
		}
		req.At = time.Unix(0, 0).UTC()
		req.State = game.New("", make([]game.Player, *players), *teams, true, 0, 90, req.At).Fork(rand.New(rand.NewPCG(cfg.Seed, 12345)).IntN)
		req.State.Configure(*mode, *mode, 30)
	}
	if req.At.IsZero() {
		log.Fatal("at is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	start := time.Now()
	out := map[string]any{"runs": cfg.Runs, "seed": cfg.Seed}
	if len(req.Actions) > 0 {
		c, err := cfg.Compare(ctx, req.State, req.At, req.Actions)
		if err != nil {
			log.Fatal(err)
		}
		out["comparison"] = c
	} else {
		f, err := cfg.Evaluate(ctx, req.State, req.At)
		if err != nil {
			log.Fatal(err)
		}
		out["forecast"] = f
	}
	out["players"] = analysis.Facts(req.State)
	if req.State.Phase == "roll" {
		d, err := analysis.Rolls(req.State, req.At)
		if err != nil {
			log.Fatal(err)
		}
		out["rolls"] = d
	}
	fmt.Fprintln(os.Stderr, "elapsed:", time.Since(start))
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		log.Fatal(err)
	}
}
