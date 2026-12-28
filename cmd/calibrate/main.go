// Command calibrate reads completed games and reports aggregate metrics only.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"monopoly/internal/analysis"
	"monopoly/internal/lobby"
)

func main() {
	mode := flag.String("mode", "regular", "one game mode")
	round := flag.Int("round", 6, "round to sample")
	limit := flag.Int("limit", 250, "maximum matches")
	runs := flag.Int("runs", 128, "scenarios per position")
	flag.Parse()
	if *runs < 1 || *runs > 100000 || *limit < 1 || *round < 1 {
		log.Fatal("invalid budget or round")
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	data, skipped, err := lobby.CalibrationData(ctx, db, *mode, *round, *limit, analysis.Config{Runs: *runs, Seed: 42})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Fprintf(os.Stderr, "mode=%s round=%d matches=%d skipped=%d\n", *mode, *round, len(data), skipped)
	report, ok := analysis.Calibrate(data)
	if !ok {
		fmt.Fprintln(os.Stderr, "Недостаточно завершённых партий. Коэффициент не рассчитан.")
		return
	}
	if report.Holdout < 30 {
		fmt.Fprintln(os.Stderr, "Малая контрольная выборка: только для диагностики.")
	}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		log.Fatal(err)
	}
}
