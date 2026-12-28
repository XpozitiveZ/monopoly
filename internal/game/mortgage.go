package game

const MortgageTerm = 15

func (f *Field) clearMortgage() {
	f.Mortgaged = false
	f.MortgageTurns = 0
	f.MortgageRound = 0
}

func (f *Field) release() {
	f.Owner = nil
	f.Level = 0
	f.clearMortgage()
}

// Count completed turns of the owner, not individual rolls. The turn in
// which the property was mortgaged is not one of the redemption turns.
func (g *State) ageMortgages() {
	if g.MortgageLimit() == 0 {
		return
	}
	for k := range g.Fields {
		f := &g.Fields[k]
		if !f.Mortgaged || f.Owner == nil || *f.Owner != g.Turn || f.MortgageRound == g.Round {
			continue
		}
		// Mortgages from snapshots before this rule have no counter yet.
		if f.MortgageTurns == 0 {
			f.MortgageTurns = g.MortgageLimit()
		}
		f.MortgageTurns--
		if f.MortgageTurns == 0 {
			g.log(g.Turn, "теряет %s: истёк срок залога", f.Name)
			f.release()
		} else if f.MortgageTurns == 1 {
			g.log(g.Turn, "может выкупить %s до конца следующего хода", f.Name)
		}
	}
}
