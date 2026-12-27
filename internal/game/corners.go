package game

import "time"

const (
	StakeStep = 100
	MaxStake  = 1000
)

type WheelResult struct {
	Number int    `json:"number"`
	Color  string `json:"color"`
	Amount int    `json:"amount"`
}

func (g *State) openPortal(now time.Time) {
	var targets []int
	for i, f := range g.Fields {
		if f.Kind == "property" {
			targets = append(targets, i)
		}
	}
	// Sample without replacement; save the offered targets in the snapshot.
	for i := range 3 {
		j := i + g.random(len(targets)-i)
		targets[i], targets[j] = targets[j], targets[i]
	}
	g.Portal = targets[:3]
	g.phase("portal", now, g.turnTime())
}

func wheelColor(number int) string {
	switch number {
	case 0:
		return "green"
	case 1, 3, 5, 7, 9, 12, 14, 16, 18, 19, 21, 23, 25, 27, 30, 32, 34, 36:
		return "red"
	default:
		return "black"
	}
}

func (g *State) spin(a Action, now time.Time) error {
	p := &g.Players[g.Turn]
	if a.Stake < StakeStep || a.Stake > MaxStake || a.Stake%StakeStep != 0 || a.Stake > p.Balance || (a.Color != "red" && a.Color != "black") {
		return ErrAction
	}
	n := g.random(37)
	result := &WheelResult{Number: n, Color: wheelColor(n), Amount: -a.Stake}
	if a.Color == result.Color {
		result.Amount = a.Stake
	}
	p.Balance += result.Amount
	g.Wheel = result
	g.log(g.Turn, "крутит рулетку: %d · %+dk", n, result.Amount)
	g.phase("wheelResult", now, 3*time.Second)
	return nil
}
