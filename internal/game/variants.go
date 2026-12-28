package game

import (
	"fmt"
	"time"
)

func (g *State) fast() bool { return g.ModeID == "speeddie" || g.ModeID == "disposition" }
func (g *State) MortgageLimit() int {
	switch g.ModeID {
	case "retro":
		return 0
	case "disposition":
		return 7
	}
	return MortgageTerm
}
func (g *State) distribute() {
	var baskets [3][]int
	for i := range g.Players {
		g.Players[i].Balance = 25000
	}
	for k, f := range g.Fields {
		if f.Kind != "property" {
			continue
		}
		b := 0
		switch f.Group {
		case "0", "9":
			b = 1
		case "1", "8":
			b = 2
		}
		baskets[b] = append(baskets[b], k)
	}
	give := func(k, i int) { g.Fields[k].Owner = &i; g.Players[i].Balance -= g.Fields[k].Price }
	var left []int
	for basket, xs := range baskets {
		for i := len(xs) - 1; i > 0; i-- {
			j := g.random(i + 1)
			xs[i], xs[j] = xs[j], xs[i]
		}
		// Even the most expensive first two baskets leave at least 3,800k.
		// Swap an unaffordable 4,000k lot within the last basket before dealing.
		if basket == 2 {
			for i, p := range g.Players {
				if g.Fields[xs[i]].Price > p.Balance {
					for j, k := range xs {
						if g.Fields[k].Price <= p.Balance && (j >= len(g.Players) || g.Players[j].Balance >= g.Fields[xs[i]].Price) {
							xs[i], xs[j] = xs[j], xs[i]
							break
						}
					}
				}
			}
		}
		n := len(xs) - len(xs)%len(g.Players)
		for j, k := range xs[:n] {
			give(k, j%len(g.Players))
		}
		left = append(left, xs[n:]...)
	}
	for _, k := range left {
		var leaders []int
		for i, p := range g.Players {
			if len(leaders) == 0 || p.Balance > g.Players[leaders[0]].Balance {
				leaders = []int{i}
			} else if p.Balance == g.Players[leaders[0]].Balance {
				leaders = append(leaders, i)
			}
		}
		give(k, leaders[g.random(len(leaders))])
	}
	g.UpdatePeaks()
}
func (g *State) retro() {
	first := map[string]Field{}
	for i, f := range g.Fields {
		switch {
		case i == 0:
			g.Fields[i].Description = "За круг +2 000k, без бонуса за остановку. Через 45 минут доход отключается, через 75 и 90 минут — налог 2 000k и 4 000k."
		case i == 20:
			g.Fields[i] = Field{Index: i, Kind: "park", Name: "Парк", Description: "Место для отдыха."}
		case f.Kind == "chance" || f.Group == "9":
			amount := map[int]int{2: 500, 7: -300, 12: 750, 17: -450, 22: 500, 28: -500, 33: 350, 38: -200}[i]
			if amount > 0 {
				g.Fields[i] = Field{Index: i, Kind: "bonus", Name: "Бонус", Tax: amount, Logo: "start.png", Description: "Банк выплачивает фиксированный бонус."}
			} else {
				g.Fields[i] = Field{Index: i, Kind: "fine", Name: "Штраф", Tax: -amount, Logo: "tax_luxury.png", Description: "Заплатите фиксированный штраф."}
			}
			g.Fields[i].Description += " " + fmt.Sprint(g.Fields[i].Tax) + "k"
		case len(f.Rent) > 0:
			if x, ok := first[f.Group]; ok {
				f.Price = x.Price
				f.Rent = x.Rent
				f.Mortgage = x.Mortgage
				f.Redeem = x.Redeem
			} else {
				first[f.Group] = f
			}
			switch f.Group {
			case "3":
				f.Cost = 1000
			case "5":
				f.Cost = 1500
			case "7":
				f.Cost = 2000
			}
			g.Fields[i] = f
		}
	}
}
func (g *State) crossStart(now time.Time) bool {
	elapsed := now.Sub(g.Started)
	p := &g.Players[g.Turn]
	switch {
	case g.ModeID == "retro" && elapsed >= 75*time.Minute:
		fee := 2000
		if elapsed >= 90*time.Minute {
			fee *= 2
		}
		g.chargeBank(fee, "lap", "Круговой налог", now)
		return true
	case (g.ModeID == "retro" || g.fast()) && elapsed >= 45*time.Minute:
		g.log(g.Turn, "проходит старт без выплаты")
	default:
		p.Balance += 2000
		g.log(g.Turn, "проходит старт · +2,000k")
	}
	return false
}
func (g *State) triple() bool {
	return len(g.Dice) == 3 && g.Dice[2] <= 3 && g.Dice[0] == g.Dice[1] && g.Dice[1] == g.Dice[2]
}
func (g *State) direction() int {
	if g.Players[g.Turn].Reverse {
		return -1
	}
	return 1
}
func (g *State) move(n int, now time.Time) {
	p := &g.Players[g.Turn]

	g.Travel = g.direction() * n
	p.Reverse = false
	g.phase("moving", now, time.Duration(n)*125*time.Millisecond)
}
func (g *State) choose(k int, now time.Time) {
	p := &g.Players[g.Turn]
	g.Portal = nil
	if g.Speed == "triple" {
		p.Reverse = false
	}
	if g.Speed == "bus" {
		n := (g.direction()*(k-p.Position) + 40) % 40
		g.Speed = ""
		g.move(n, now)
		return
	}
	p.Position = k
	g.log(g.Turn, "выбирает переход на %s", g.Fields[k].Name)
	g.visit(now)
}
func (g *State) expressMove(now time.Time) bool {
	p := &g.Players[g.Turn]
	for _, free := range []bool{true, false} {
		for n := 1; n <= 40; n++ {
			k := (p.Position + n) % 40
			f := g.Fields[k]
			if f.Kind != "property" || f.Mortgaged || (f.Owner == nil) != free || f.Owner != nil && *f.Owner == g.Turn {
				continue
			}
			g.log(g.Turn, "Экспресс → %s", f.Name)
			g.Portal = nil
			g.Auction = nil
			g.Payment = nil
			g.Wheel = nil
			g.Chance = nil
			p.Position = k
			if k < n {
				g.crossStart(now)
			}
			g.visit(now)
			return true
		}
	}
	return false
}
