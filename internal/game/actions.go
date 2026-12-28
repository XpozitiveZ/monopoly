package game

import (
	"crypto/rand"
	"slices"
	"time"
)

const AuctionStep = 100

type Side struct {
	Cash   int   `json:"cash"`
	Fields []int `json:"fields"`
}
type Trade struct {
	ID      string `json:"id"`
	From    int    `json:"from"`
	To      int    `json:"to"`
	Give    Side   `json:"give"`
	Receive Side   `json:"receive"`
}
type Action struct {
	Type    string `json:"type"`
	Index   int    `json:"fieldIndex"`
	To      *int   `json:"to"`
	Give    Side   `json:"give"`
	Receive Side   `json:"receive"`
	TradeID string `json:"tradeId"`
	Bullets int    `json:"bullets,omitempty"`
	Faces   []int  `json:"faces,omitempty"`
}

func (g *State) count(f Field) (owned, total, minLevel, maxLevel int) {
	minLevel = 5
	for k := range g.Fields {
		x := &g.Fields[k]
		if x.Group != f.Group {
			continue
		}
		total++
		minLevel = min(minLevel, x.Level)
		maxLevel = max(maxLevel, x.Level)
		if x.Owner != nil && f.Owner != nil && *x.Owner == *f.Owner && (!x.Mortgaged || len(f.Fleet) > 0 && g.ModeID != "retro") {
			owned++
		}
	}
	return
}
func (g *State) Rate(f Field) int {
	if f.Owner == nil {
		return f.Price
	}
	if f.Mortgaged {
		return 0
	}
	count, size, _, _ := g.count(f)
	if len(f.Fleet) > 0 {
		return f.Fleet[count-1]
	}
	if len(f.Multipliers) > 0 {
		return f.Multipliers[count-1]
	}
	if f.Level == 0 && count == size {
		return f.Rent[0] * 2
	}
	return f.Rent[f.Level]
}
func (g *State) capital(i int) int {
	v := g.Players[i].Balance
	for _, f := range g.Fields {
		if f.Owner != nil && *f.Owner == i && !f.Mortgaged {
			v += f.Mortgage + f.Level*f.Cost
		}
	}
	return v
}
func (g *State) Options(i int, f Field) []string {
	if !g.Active(i) || g.Turn != i || f.Owner == nil || *f.Owner != i {
		return nil
	}
	balance := g.Players[i].Balance
	if g.Phase != "roll" && !((g.Phase == "rent" || g.Phase == "debt") && g.Payment != nil && balance < g.Payment.Fee) {
		return nil
	}
	count, size, lowest, highest := g.count(f)
	if g.freeBuild() {
		count = size
		lowest, highest = f.Level, f.Level
	}
	var opts []string
	if g.Phase == "roll" {
		canBuild := !g.Built[f.Group] || (g.ModeID == "disposition" && !g.Players[i].Sold)
		even := g.fast() || f.Level == lowest
		if canBuild && even && !f.Mortgaged && len(f.Rent) > 0 && count == size && f.Level < 5 && balance >= f.Cost {
			opts = append(opts, "build")
		}
		if f.Mortgaged && balance >= f.Redeem {
			opts = append(opts, "redeem")
		}
	}
	if f.Level > 0 && f.Level == highest {
		opts = append(opts, "sell")
	}
	if !f.Mortgaged && highest == 0 {
		opts = append(opts, "mortgage")
	}
	return opts
}
func (g *State) Allowed(i int) []string {
	out := []string{}
	if !g.Active(i) || g.Phase == "finished" {
		return out
	}
	out = append(out, "surrender")
	if g.Deal != nil && g.Deal.From == i {
		out = append(out, "cancelTrade")
	}
	if g.Actor() != i {
		return out
	}
	p := g.Players[i]
	switch g.Phase {
	case "roll":
		out = append(out, "roll", "propose")
		if p.Jail > 0 && p.Balance >= 500 {
			out = append(out, "release")
		}
	case "debt":
		if p.Balance >= g.Payment.Fee {
			out = append(out, "payDebt")
		}
	case "rent":
		if p.Balance >= g.Payment.Fee {
			out = append(out, "payRent")
		}
	case "buy":
		if g.ModeID == "retro" {
			out = append(out, "declineBuy")
		} else {
			out = append(out, "auction")
		}
		if p.Balance >= g.PurchasePrice {
			out = append(out, "buy")
		}
	case "auction":
		out = append(out, "pass")
		if p.Balance >= g.Auction.Price {
			out = append(out, "bid")
		}
	case "trade":
		out = append(out, "accept", "decline")
	case "chance":
		out = append(out, "dismissChance")
	case "portalOffer":
		out = append(out, "openPortal", "skipCorner")
	case "portal", "speedChoice":
		out = append(out, "jump")
		if g.Phase == "portal" && len(g.Portal) < 39 && p.Balance >= 500 {
			out = append(out, "addDirection")
		}
	case "roulette":
		out = append(out, "spin", "skipCorner")
	case "jackpot":
		out = append(out, "jackpot")
	case "wheelResult":
		out = append(out, "dismissWheel")
	}
	return out
}
func (g *State) purchase(i, index, amount int) {
	g.Players[i].Balance -= amount
	g.Fields[index].Owner = &i
	g.log(i, "покупает %s за %dk", g.Fields[index].Name, amount)
}
func (g *State) bid(accept bool, now time.Time) {
	a := g.Auction
	i := a.Queue[0]
	a.Queue = a.Queue[1:]
	if accept {
		if a.Leader != nil {
			a.Queue = append(a.Queue, *a.Leader)
		}
		a.Leader = &i
		g.log(i, "предлагает %dk", a.Price)
		a.Price += AuctionStep
	} else {
		g.log(i, "отказывается от ставки")
	}
	g.nextBid(now)
}

func (g *State) nextBid(now time.Time) {
	a := g.Auction
	// A bidder cannot raise cash during the auction. Do not start a timer
	// for someone whose only possible response would be to pass.
	for len(a.Queue) > 0 && g.Players[a.Queue[0]].Balance < a.Price {
		g.log(a.Queue[0], "пропускает ставку: недостаточно средств")
		a.Queue = a.Queue[1:]
	}
	if len(a.Queue) == 0 {
		if a.Leader != nil {
			g.purchase(*a.Leader, a.Index, a.Price-AuctionStep)
		} else {
			g.log(g.Turn, "завершает аукцион без ставок")
		}
		g.finish(now)
	} else {
		g.phase("auction", now, 10*time.Second)
	}
}
func (g *State) validSide(i int, side Side) bool {
	if side.Cash < 0 || side.Cash > g.Players[i].Balance {
		return false
	}
	seen := map[int]bool{}
	for _, k := range side.Fields {
		if k < 0 || k >= len(g.Fields) || seen[k] {
			return false
		}
		seen[k] = true
		f := g.Fields[k]
		if f.Owner == nil || *f.Owner != i || (f.Mortgaged && g.ModeID == "retro") {
			return false
		}
		if _, _, _, highest := g.count(f); f.Level > 0 || (!g.freeBuild() && highest > 0) {
			return false
		}
	}
	return true
}
func (g *State) Apply(i int, a Action, now time.Time) error {
	if due := g.NextDeadline(); due != nil && !now.Before(*due) {
		return ErrAction
	}
	if !slices.Contains(g.Allowed(i), a.Type) {
		if a.Index < 0 || a.Index >= len(g.Fields) || !slices.Contains(g.Options(i, g.Fields[a.Index]), a.Type) {
			return ErrAction
		}
	}
	p := &g.Players[i]
	switch a.Type {
	case "roll":
		g.Dice = []int{g.random(6) + 1, g.random(6) + 1}
		if g.RollSize() == 3 {
			g.Dice = append(g.Dice, g.random(6)+1)
			g.log(i, "выбрасывает %d:%d:%s", g.Dice[0], g.Dice[1], []string{"", "1", "2", "3", "Автобус", "Автобус", "Экспресс"}[g.Dice[2]])
		} else {
			g.log(i, "выбрасывает %d:%d", g.Dice[0], g.Dice[1])
		}
		g.phase("dice", now, 1150*time.Millisecond)
	case "surrender":
		g.Eliminate(i, "surrendered", now)
	case "release":
		p.Jail = 0
		p.Balance -= 500
		g.log(i, "выходит из тюрьмы · −500k")
	case "dismissChance":
		g.resolveChance(now)
	case "openPortal":
		for range 3 {
			g.addDirection()
		}
		g.Phase = "portal"
	case "addDirection":
		p.Balance -= 500
		g.addDirection()
		g.log(i, "открывает направление за 500k")
	case "jackpot":
		return g.jackpot(a, now)
	case "jump":
		if !slices.Contains(g.Portal, a.Index) {
			return ErrAction
		}
		g.choose(a.Index, now)
	case "skipCorner":
		g.log(i, "отказывается от действия на угловом поле")
		g.finish(now)
	case "spin":
		return g.spin(a, now)
	case "dismissWheel":
		g.endWheel(now)
	case "declineBuy":
		g.finish(now)
	case "buy":
		g.purchase(i, p.Position, g.PurchasePrice)
		p.Discount = 0
		g.finish(now)
	case "payRent", "payDebt":
		g.settle(now)
	case "auction":
		a := &Auction{Index: p.Position, Price: g.Fields[p.Position].Price}
		for n := 1; n < len(g.Players); n++ {
			k := (i + n) % len(g.Players)
			if g.Active(k) {
				a.Queue = append(a.Queue, k)
			}
		}
		g.Auction = a
		g.log(i, "выставляет %s на аукцион за %dk", g.Fields[p.Position].Name, a.Price)
		g.nextBid(now)
	case "bid", "pass":
		g.bid(a.Type == "bid", now)
	case "build", "sell", "mortgage", "redeem":
		f := &g.Fields[a.Index]
		before := p.Balance
		switch a.Type {
		case "build":
			if g.Built == nil {
				g.Built = map[string]bool{}
			}
			g.Built[f.Group] = true
			f.Level++
			p.Balance -= f.Cost
		case "sell":
			f.Level--
			p.Balance += f.Cost
			p.Sold = true
		case "mortgage":
			f.Mortgaged = true
			f.MortgageRound = g.Round
			f.MortgageTurns = g.MortgageLimit()
			p.Balance += f.Mortgage
		case "redeem":
			f.clearMortgage()
			p.Balance -= f.Redeem
		}
		label := map[string]string{"build": "Строительство дома", "sell": "Продажа дома", "mortgage": "Залог", "redeem": "Выкуп"}[a.Type]
		if a.Type == "build" && f.Level == 5 {
			label = "Строительство отеля"
		} else if a.Type == "sell" && f.Level == 4 {
			label = "Продажа отеля"
		}
		g.log(i, "%s · %s · %+dk", label, f.Name, p.Balance-before)
	case "propose":
		if a.To == nil || *a.To == i || !g.Active(*a.To) || !g.validSide(i, a.Give) || !g.validSide(*a.To, a.Receive) ||
			!g.fair(a.Give, a.Receive) {
			return ErrAction
		}
		if a.Give.Fields == nil {
			a.Give.Fields = []int{}
		}
		if a.Receive.Fields == nil {
			a.Receive.Fields = []int{}
		}
		g.TradeRemaining = g.Remaining
		if g.Deadline != nil {
			g.TradeRemaining = g.Deadline.Sub(now)
		}
		id := "simulation"
		if !g.simulation {
			id = rand.Text()
		}
		g.Deal = &Trade{id, i, *a.To, a.Give, a.Receive}
		g.phase("trade", now, 30*time.Second)
		g.log(i, "предлагает договор игроку %s", g.Players[*a.To].Name)
	case "accept", "decline", "cancelTrade":
		d := g.Deal
		if a.TradeID != d.ID {
			return ErrAction
		}
		if a.Type == "accept" {
			if !g.validSide(d.From, d.Give) || !g.validSide(d.To, d.Receive) || !g.fair(d.Give, d.Receive) {
				return ErrAction
			}
			delta := d.Give.Cash - d.Receive.Cash
			p.Balance += delta
			g.Players[d.From].Balance -= delta
			for _, k := range d.Give.Fields {
				g.Fields[k].Owner = &d.To
			}
			for _, k := range d.Receive.Fields {
				g.Fields[k].Owner = &d.From
			}
			g.log(i, "принимает договор")
		} else if a.Type == "cancelTrade" {
			g.log(i, "отзывает договор")
		} else {
			g.log(i, "отклоняет договор")
		}
		g.Deal = nil
		g.phase("roll", now, g.TradeRemaining)
	}
	return nil
}
func (g *State) fair(a, b Side) bool {
	total := func(s Side) int {
		v := s.Cash
		for _, k := range s.Fields {
			f := g.Fields[k]
			if f.Mortgaged {
				v += f.Mortgage
			} else {
				v += f.Price
			}
		}
		return v
	}
	x, y := total(a), total(b)
	return min(x, y) > 0 && max(x, y)-min(x, y) <= max(x, y)/2
}
