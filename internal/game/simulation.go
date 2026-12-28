package game

import (
	"maps"
	"slices"
)

func copyPtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// Fork takes a detached, anonymous snapshot. Call on an immutable state, not
// concurrently with a live writer. Each branch owns its random stream.
func (g *State) Fork(draw func(int) int) *State {
	if draw == nil {
		panic("simulation requires an independent random stream")
	}
	v := *g
	v.simulation = true
	v.draw = draw
	v.Room = ""
	v.Title = ""
	v.Messages = nil
	v.Players = slices.Clone(g.Players)
	for i := range v.Players {
		p := &v.Players[i]
		p.ID = int64(i + 1)
		p.Name = ""
		p.Avatar = nil
	}
	v.Fields = slices.Clone(g.Fields)
	for i := range v.Fields {
		f := &v.Fields[i]
		f.Owner = copyPtr(f.Owner)
		f.Rent = slices.Clone(f.Rent)
		f.Fleet = slices.Clone(f.Fleet)
		f.Multipliers = slices.Clone(f.Multipliers)
	}
	v.Built = maps.Clone(g.Built)
	v.Dice = slices.Clone(g.Dice)
	v.Portal = slices.Clone(g.Portal)
	v.WinningTeams = slices.Clone(g.WinningTeams)
	v.Winner = copyPtr(g.Winner)
	v.Deadline = copyPtr(g.Deadline)
	v.EndsAt = copyPtr(g.EndsAt)
	v.Ended = copyPtr(g.Ended)
	v.Payment = copyPtr(g.Payment)
	v.Chance = copyPtr(g.Chance)
	v.Wheel = copyPtr(g.Wheel)
	if w := v.Wheel; w != nil {
		w.Faces = slices.Clone(w.Faces)
	}
	v.Auction = copyPtr(g.Auction)
	if a := v.Auction; a != nil {
		a.Leader = copyPtr(a.Leader)
		a.Queue = slices.Clone(a.Queue)
	}
	v.Deal = copyPtr(g.Deal)
	if d := v.Deal; d != nil {
		d.Give.Fields = slices.Clone(d.Give.Fields)
		d.Receive.Fields = slices.Clone(d.Receive.Fields)
	}
	return &v
}

func (g *State) Liquidation(i int) int { return g.capital(i) }
func (g *State) Automatic() bool       { return g.automatic() }
func (g *State) RollSize() int {
	if g.fast() && g.Round >= 7 && g.Players[g.Turn].Jail == 0 {
		return 3
	}
	return 2
}
