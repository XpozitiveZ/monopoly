package analysis

import (
	"monopoly/internal/game"
	"testing"
	"time"
)

func TestHeldOutCalibration(t *testing.T) {
	if _, ok := Calibrate(nil); ok {
		t.Fatal("empty sample")
	}
	o := Observation{Prediction: []float64{1, 0}, Equal: []float64{.5, .5}, Capital: []float64{.25, .75}, Outcome: []float64{1, 0}}
	other := o
	other.Outcome = []float64{0, 1}
	report, ok := Calibrate([]Observation{o, o, o, other, other})
	if !ok || report.Training != 4 || report.Holdout != 1 || report.ModelWeight != .5 || report.Brier.Model != 2 || report.Brier.Equal != .5 || report.Brier.Adjusted != 1.125 {
		t.Fatal(report)
	}
}
func TestReviewBeforeOutcome(t *testing.T) {
	g := start("regular", 2, false, 0)
	if r := ReviewMove(t.Context(), g, epoch, game.Action{Type: "roll"}); r == nil || r.Mark != "dice" {
		t.Fatal(r)
	}
	g.Phase = "rent"
	g.Payment = &game.Payment{Owner: 1, Fee: 500}
	if r := ReviewMove(t.Context(), g, epoch, game.Action{Type: "payRent"}); r == nil || r.Mark != "book" {
		t.Fatal(r)
	}
	g = start("timed", 2, false, 0)
	g.Phase = "trade"
	g.Deal = &game.Trade{ID: "test", From: 0, To: 1, Give: game.Side{Cash: 500}, Receive: game.Side{Cash: 1000}}
	g.Players[1].Balance += 100
	end := epoch.Add(time.Second)
	g.EndsAt = &end
	g.TradeRemaining = time.Minute
	r := ReviewMove(t.Context(), g, epoch, game.Action{Type: "accept", TradeID: "test"})
	if r == nil || r.Mark != "??" || r.Loss != 1 || r.Best != "Отклонить договор" {
		t.Fatal(r)
	}
}
