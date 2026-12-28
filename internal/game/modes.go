package game

import (
	"slices"
	"time"
)

// Configure is called once before the first snapshot is committed.
// Persisting the resulting order and ownership makes reconnects deterministic.
func (g *State) Configure(mode, title string, minutes int) {
	g.ModeID = mode
	g.Title = title
	if mode == "timed" {
		g.EndsAt = after(g.Started, time.Duration(minutes)*time.Minute)
	}
	if g.fast() {
		g.Fields[0].Description = "За прохождение старта +2 000k первые 45 минут. За остановку ещё +1 000k."
	}
	if mode == "retro" {
		g.retro()
		return
	}
	if mode == "disposition" {
		g.distribute()
		return
	}
	if !g.freeBuild() {
		return
	}
	var indexes []int
	for i, f := range g.Fields {
		if f.Kind == "property" {
			indexes = append(indexes, i)
		}
	}
	for i := len(indexes) - 1; i > 0; i-- {
		j := g.random(i + 1)
		indexes[i], indexes[j] = indexes[j], indexes[i]
	}
	original := slices.Clone(g.Fields)
	j := 0
	for i, f := range original {
		if f.Kind != "property" {
			continue
		}
		g.Fields[i] = original[indexes[j]]
		g.Fields[i].Index = i
		j++
	}
	g.UpdatePeaks()
}
func (g *State) freeBuild() bool { return g.ModeID == "rearrange-v3" }
func (g *State) steps() int {
	sum := 0
	for i, n := range g.Dice {
		if i == 2 && n > 3 {
			break
		}
		sum += n
	}
	return sum
}
func (g *State) NextDeadline() *time.Time {
	if g.Phase == "finished" {
		return nil
	}
	if g.EndsAt != nil && (g.Deadline == nil || g.EndsAt.Before(*g.Deadline)) {
		return g.EndsAt
	}
	return g.Deadline
}
func (g *State) Won(team int) bool {
	return (g.Winner != nil && *g.Winner == team) || slices.Contains(g.WinningTeams, team)
}
func (g *State) complete(now time.Time, winners []int) {
	g.WinningTeams = winners
	g.Winner = &winners[0]
	g.Phase = "finished"
	g.Ended = &now
	g.Deadline = nil
	g.Payment = nil
	g.Auction = nil
	g.Deal = nil
	g.Chance = nil
	g.Portal = nil
	g.Wheel = nil
}
func (g *State) finishTimed() {
	// An unpaid obligation must not inflate the debtor's capital at the buzzer.
	totals := map[int]int{}
	for i, p := range g.Players {
		if g.Active(i) {
			totals[p.Team] += g.Assets(i)
		}
	}
	if d := g.Payment; d != nil {
		totals[g.Players[g.Turn].Team] -= d.Fee
		if d.Owner != bank {
			totals[g.Players[d.Owner].Team] += d.Fee
		}
	}
	best := -1
	var winners []int
	for team, total := range totals {
		if total > best {
			best = total
			winners = nil
		}
		if total == best {
			winners = append(winners, team)
		}
	}
	slices.Sort(winners)
	g.log(g.Turn, "Время вышло. Лучший капитал: %dk", best)
	g.complete(*g.EndsAt, winners)
}
