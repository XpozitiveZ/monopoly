package game

import "time"

var chanceCards = []Chance{
	{"cash", "Банк выплатил вам дивиденды", 500},
	{"cash", "Ремонт офиса", -300},
	{"cash", "Победа в конкурсе стартапов", 1000},
	{"shield", "Страховой полис: следующая аренда дешевле на 500k", 500},
	{"start", "Возвращайтесь на старт с выплатой за круг по текущим правилам", 0},
	{"cash", "Налоговая вернула переплату", 350},
	{"cash", "Штраф за нарушение парковки", -200},
	{"cash", "Продажа патента", 750},
	{"cash", "Оплатите услуги аудитора", -450},
	{"cash", "Грант на развитие бизнеса", 1200},
	{"repair", "Ремонт недвижимости", 0},
	{"back", "Вернитесь на три поля назад", 0},
	{"fleet", "Перейдите к ближайшей автомобильной компании", 0},
	{"jail", "Отправляйтесь в тюрьму без выплаты за старт", 0},
	{"skip", "Отозвана лицензия. Пропустите следующий ход", 0},
	{"reverse", "Перекрытие улиц: следующий бросок ведёт назад", 0},
	{"discount", "Купон инвестора: скидка 20% на следующую прямую покупку", 20},
	{"discount", "Сезонная распродажа: следующая компания дешевле на 10% вне торгов", 10},
	{"shield", "Арендные каникулы: скидка до 800k на следующую аренду", 800},
	{"bail", "Адвокат на связи: следующая отправка в тюрьму отменена", 0},
	{"extra", "Второе дыхание: ещё один ход", 0},
	{"turn", "Разворот: отправляйтесь на противоположную сторону поля", 20},
	{"turn", "Бесплатное такси: вперёд на 5 клеток", 5},
	{"turn", "Попутный ветер: вперёд на 2 клетки", 2},
	{"turn", "Неверный съезд: назад на одну клетку", -1},
	{"turn", "Забыли портфель: вернитесь на 4 клетки", -4},
	{"turn", "Поезд без остановок: вперёд на 10 клеток", 10},
	{"turn", "Разводной мост: назад на 6 клеток", -6},
	{"goto", "Рекламная съёмка: отправляйтесь на первую клетку после старта", 1},
	{"goto", "Встреча с адвокатом: посетите тюрьму как гость", 10},
	{"goto", "Выходной: переместитесь на противоположный старту угол", 20},
	{"goto", "Автосалон: отправляйтесь к первому автодилеру", 5},
	{"goto", "Деловой ужин: отправляйтесь к первому ресторану", 26},
	{"goto", "Отпуск: заселитесь в первую гостиницу", 31},
	{"goto", "Презентация смартфона: переместитесь на последнюю клетку", 39},
	{"goto", "Командировка: отправляйтесь к первой авиакомпании", 21},
	{"goto", "Экскурсия по городу: клетка № 15", 15},
	{"nearest", "Инсайдерская наводка: к ближайшей свободной компании", 0},
	{"home", "Проверка филиалов: к ближайшей собственной компании", 0},
	{"asset", "Бонус акционера: 75k за каждую незаложенную компанию, до 900k", 75},
	{"asset", "Инвентаризация: 50k расходов за каждую действующую компанию, до 600k", -50},
	{"branches", "Премия архитектора: 100k за каждый уровень застройки, до 1000k", 100},
	{"pledges", "Компенсация процентов: 100k за каждый залог, до 600k", 100},
	{"pledges", "Банковская комиссия: 50k за каждый залог, до 300k", -50},
	{"savings", "Проценты на остаток: 3% наличных, до 600k", 3},
	{"savings", "Сбор на благоустройство: 2% наличных, до 500k", -2},
	{"dice", "Фестиваль: 50k за каждое очко на основных кубиках", 50},
	{"dice", "Платная дорога: 30k за каждое очко на основных кубиках", -30},
	{"crowd", "Сетевой эффект: 150k за каждого активного соперника", 150},
	{"crowd", "Банкет: расходы по 100k за каждого активного соперника", -100},
	{"lottery", "Лотерея: случайный выигрыш от 100 до 600k", 0},
	{"refund", "Возмещение ремонта: до 500k наличными при наличии залога", 0},
	{"cash", "Продажа удачного доменного имени", 400},
	{"cash", "Восстановление серверов после грозы", -350},
	{"cash", "Приз за лучший городской проект", 650},
	{"cash", "Срочная доставка оборудования", -250},
	{"cash", "Возврат залога за офис", 300},
	{"cash", "Штраф за шумную вечеринку", -150},
	{"cash", "Доход от продажи лицензии", 550},
	{"cash", "Переезд в новый офис", -400},
}

// Store the complete outcome before revealing it. Reconnecting or closing
// the popup never draws another card or repeats a completed payment.
func (g *State) drawChance(now time.Time) {
	c := chanceCards[g.random(len(chanceCards))]
	p := g.Players[g.Turn]
	switch c.Effect {
	case "asset", "branches", "pledges", "refund":
		unit := c.Amount
		c.Amount = 0
		for _, f := range g.Fields {
			if f.Owner == nil || *f.Owner != g.Turn {
				continue
			}
			switch c.Effect {
			case "asset":
				if !f.Mortgaged {
					c.Amount += unit
				}
			case "branches":
				c.Amount += f.Level * unit
			case "pledges":
				if f.Mortgaged {
					c.Amount += unit
				}
			case "refund":
				if f.Mortgaged {
					c.Amount = max(c.Amount, min(500, f.Redeem))
				}
			}
		}
		if c.Effect == "branches" {
			c.Amount = min(c.Amount, 1000)
		} else if c.Effect == "pledges" {
			c.Amount = min(600, max(-300, c.Amount))
		} else {
			c.Amount = min(900, max(-600, c.Amount))
		}
		c.Effect = "cash"
	case "savings":
		c.Amount = min(600, max(-500, p.Balance*c.Amount/100))
		c.Effect = "cash"
	case "dice":
		c.Amount *= g.Dice[0] + g.Dice[1]
		c.Effect = "cash"
	case "crowd":
		n := 0
		for i, x := range g.Players {
			if g.Active(i) && x.Team != p.Team {
				n++
			}
		}
		c.Amount *= n
		c.Effect = "cash"
	case "lottery":
		c.Amount = (1 + g.random(6)) * 100
		c.Effect = "cash"
	}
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
		g.crossStart(now)
		g.visit(now)
		return
	case "skip":
		p.Skip = true
	case "reverse":
		p.Reverse = true
	case "extra":
		g.Extra = true
	case "discount":
		p.Discount = max(p.Discount, c.Amount)
	case "shield":
		p.Shield = max(p.Shield, c.Amount)
	case "bail":
		p.Bail = true
	case "turn":
		p.Position = (p.Position + c.Amount + 40) % 40
		if c.Amount > 0 && p.Position < c.Amount {
			g.crossStart(now)
		}
		g.visit(now)
		return
	case "goto":
		p.Position = c.Amount
		g.visit(now)
		return
	case "nearest", "home":
		for n := 1; n < 40; n++ {
			k := (p.Position + n) % 40
			f := g.Fields[k]
			if f.Kind == "property" && (c.Effect == "nearest" && f.Owner == nil || c.Effect == "home" && f.Owner != nil && *f.Owner == g.Turn) {
				p.Position = k
				g.visit(now)
				return
			}
		}
		g.log(g.Turn, "нет подходящих компаний")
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
				g.crossStart(now)
			}
			p.Position = k
			g.visit(now)
			return
		}
	}
	g.finish(now)
}
