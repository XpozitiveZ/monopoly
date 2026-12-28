package game

import "time"

const bank = -1

func (g *State) chargeBank(fee int, reason, name string, now time.Time) {
	g.invoice(Payment{Index: g.Players[g.Turn].Position, Owner: bank, Name: name, Reason: reason, Fee: fee}, now)
}

// Rent always needs confirmation. Bank charges pause only when liquidation
// is necessary, so a tax or the third failed jail roll cannot bypass assets.
func (g *State) invoice(v Payment, now time.Time) {
	v.Available = g.capital(g.Turn)
	g.Payment = &v
	if v.Available < v.Fee {
		g.log(g.Turn, "не может оплатить %s: требуется %dk, доступно %dk, не хватает %dk", v.Name, v.Fee, v.Available, v.Fee-v.Available)
		g.phase("bankruptcy", now, g.turnTime())
		return
	}
	if v.Owner != bank {
		g.phase("rent", now, g.turnTime())
	} else if g.Players[g.Turn].Balance < v.Fee {
		g.phase("debt", now, g.turnTime())
	} else {
		g.settle(now)
	}
}

func (g *State) settle(now time.Time) {
	v := g.Payment
	g.Payment = nil
	g.Players[g.Turn].Balance -= v.Fee
	if v.Owner != bank {
		g.Players[v.Owner].Balance += v.Fee
		g.Players[v.Owner].Score += v.Fee
		g.log(g.Turn, "платит %dk за аренду %s → %s", v.Fee, v.Name, g.Players[v.Owner].Name)
	} else {
		g.log(g.Turn, "%s · −%dk", v.Name, v.Fee)
		if v.Reason == "lap" {
			g.visit(now)
			return
		}
		if v.Reason == "jail" && g.ModeID != "retro" {
			g.startMovement(now)
			return
		}
	}
	g.finish(now)
}
