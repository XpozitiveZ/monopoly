package game

import "time"

var chanceCards = []Chance{
	{"cash", "Банк выплатил вам дивиденды", 500},
	{"cash", "Ремонт офиса", -300},
	{"cash", "Победа в конкурсе стартапов", 1000},
	{"cash", "Оплатите страховку", -150},
	{"start", "Отправляйтесь на старт", 3000},
	{"cash", "Налоговая вернула переплату", 350},
	{"cash", "Штраф за нарушение парковки", -200},
	{"cash", "Продажа патента", 750},
	{"cash", "Оплатите услуги аудитора", -450},
	{"cash", "Грант на развитие бизнеса", 1200},
	{"repair", "Ремонт недвижимости", 0},
	{"back", "Вернитесь на три поля назад", 0},
	{"fleet", "Перейдите к ближайшей автомобильной компании", 0},
	{"jail", "Отправляйтесь в тюрьму без выплаты за старт", 0},
}

// Store the complete outcome before revealing it. Reconnecting or closing
// the popup never draws another card or repeats a completed payment.
func (g *State) drawChance(now time.Time) {
	c := chanceCards[g.random(len(chanceCards))]
	if c.Effect == "repair" {
		for _, f := range g.Fields {
			if f.Owner == nil || *f.Owner != g.Turn {
				continue
			}
			if f.Level == 5 {
				c.Amount -= 500
			} else {
				c.Amount -= 100 * f.Level
			}
		}
		if c.Amount == 0 {
			c.Text = "Ремонт не требуется. Расходов нет"
		}
	}
	g.Chance = &c
	g.log(g.Turn, "Шанс: %s", c.Text)
	g.phase("chance", now, 5*time.Second)
}

func (g *State) resolveChance(now time.Time) {
	c := g.Chance
	g.Chance = nil
	p := &g.Players[g.Turn]
	switch c.Effect {
	case "": // Previous snapshots already applied their cash effect at draw time.
	case "start":
		p.Position = 0
		p.Balance += c.Amount
		g.log(g.Turn, "получает %dk за старт", c.Amount)
	case "cash", "repair":
		if c.Amount < 0 {
			g.chargeBank(-c.Amount, "chance", c.Text, now)
			return
		}
		p.Balance += c.Amount
		if c.Amount > 0 {
			g.log(g.Turn, "получает %dk", c.Amount)
		}
	case "jail":
		g.jail()
	case "back":
		p.Position = (p.Position + len(g.Fields) - 3) % len(g.Fields)
		g.visit(now)
		return
	case "fleet":
		for n := 1; n <= len(g.Fields); n++ {
			k := (p.Position + n) % len(g.Fields)
			if len(g.Fields[k].Fleet) == 0 {
				continue
			}
			if k < p.Position {
				p.Balance += 2000
				g.log(g.Turn, "проходит старт · +2,000k")
			}
			p.Position = k
			g.visit(now)
			return
		}
	}
	g.finish(now)
}
