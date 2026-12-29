// Package game contains the classic game's rules. Callers serialize changes per room.
package game

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"time"
)

//go:embed board.json
var board []byte

type Player struct {
	BotModel       string `json:"botModel,omitempty"`
	LastOfferRound int    `json:"lastOfferRound,omitempty"`
	Sold           bool   `json:"sold"`
	Skip           bool   `json:"skip"`
	Reverse        bool   `json:"reverse"`
	Discount       int    `json:"discount"`
	Shield         int    `json:"shield"`

	Bail        bool    `json:"bail"`
	PeakCapital int     `json:"peakCapital"`
	ID          int64   `json:"userId"`
	Name        string  `json:"name"`
	Avatar      *string `json:"avatar"`
	Team        int     `json:"team"`
	Balance     int     `json:"balance"`
	Score       int     `json:"score"`
	Position    int     `json:"position"`
	Jail        int     `json:"jail"`
	Status      string  `json:"status"`
	Connected   bool    `json:"connected"`
}
type Field struct {
	Index         int    `json:"index"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Logo          string `json:"logo,omitempty"`
	Description   string `json:"description,omitempty"`
	Group         string `json:"group,omitempty"`
	Price         int    `json:"price,omitempty"`
	Tax           int    `json:"tax,omitempty"`
	Rent          []int  `json:"rent,omitempty"`
	Multipliers   []int  `json:"multipliers,omitempty"`
	Fleet         []int  `json:"fleetRent,omitempty"`
	Cost          int    `json:"buildCost,omitempty"`
	Owner         *int   `json:"owner"`
	Level         int    `json:"level"`
	Mortgaged     bool   `json:"mortgaged"`
	MortgageTurns int    `json:"mortgageTurns"`
	MortgageRound int    `json:"mortgageRound"`
	Mortgage      int    `json:"mortgageValue,omitempty"`
	Redeem        int    `json:"redeemCost,omitempty"`
	Label         int    `json:"labelValue"`
	Unit          string `json:"labelUnit,omitempty"`
}
type Payment struct {
	Available int    `json:"available"`
	Reason    string `json:"reason,omitempty"`
	Index     int    `json:"fieldIndex"`
	Owner     int    `json:"owner"`
	Name      string `json:"name"`
	Fee       int    `json:"fee"`
}
type Auction struct {
	Index  int   `json:"fieldIndex"`
	Price  int   `json:"price"`
	Leader *int  `json:"leader"`
	Queue  []int `json:"queue"`
}
type Chance struct {
	Effect string `json:"effect,omitempty"`
	Text   string `json:"text"`
	Amount int    `json:"amount"`
}
type Message struct {
	Version   int64  `json:"version,omitempty"`
	ID        string `json:"id"`
	Player    *int   `json:"player"`
	Name      string `json:"name,omitempty"`
	Chat      bool   `json:"chat"`
	Channel   string `json:"channel"`
	Recipient *int   `json:"recipient,omitempty"`
	Text      string `json:"text"`
}
type State struct {
	Built         map[string]bool `json:"built"`
	Travel        int             `json:"travel"`
	Express       bool            `json:"express"`
	Speed         string          `json:"speed"`
	PurchasePrice int             `json:"purchasePrice"`
	ModeID        string          `json:"modeId"`
	Title         string          `json:"title"`
	EndsAt        *time.Time      `json:"endsAt"`
	WinningTeams  []int           `json:"winningTeams,omitempty"`
	draw          func(int) int   // Local simulations and tests only; never serialized.
	Room          string          `json:"roomId"`
	Version       int64           `json:"version"`
	Players       []Player        `json:"players"`
	Fields        []Field         `json:"fields"`
	Timers        bool            `json:"timers"`
	TurnSeconds   int             `json:"turnSeconds"`
	Teams         bool            `json:"teams"`
	Started       time.Time       `json:"started"`
	Deadline      *time.Time      `json:"deadline"`
	Remaining     time.Duration   `json:"remaining"`
	Phase         string          `json:"phase"`
	Turn          int             `json:"turn"`
	Round         int             `json:"round"`
	Dice          []int           `json:"dice"`
	Doubles       int             `json:"doubles"`
	Extra         bool            `json:"extra"`

	Payment        *Payment      `json:"payment"`
	Auction        *Auction      `json:"auction"`
	Chance         *Chance       `json:"chance"`
	Portal         []int         `json:"portal"`
	Wheel          *WheelResult  `json:"wheel"`
	TradeRemaining time.Duration `json:"tradeRemaining"`
	Deal           *Trade        `json:"deal"`
	Messages       []Message     `json:"messages"`
	Winner         *int          `json:"winner"`
	Ended          *time.Time    `json:"ended,omitempty"`
	simulation     bool
}

const DefaultTurnSeconds = 75

func (g *State) turnTime() time.Duration {
	// Older snapshots have no turnSeconds. Untimed rooms use the standard
	// disconnect grace period regardless of the previous picker selection.
	if !g.Timers || g.TurnSeconds == 0 {
		return DefaultTurnSeconds * time.Second
	}
	return time.Duration(g.TurnSeconds) * time.Second
}

var ErrAction = errors.New("Действие недоступно в текущей фазе")

func New(id string, players []Player, teams, timers bool, corner, turnSeconds int, now time.Time) *State {
	g := &State{Room: id, ModeID: "regular", Title: "Обычная игра", Version: 1, Players: players, Teams: teams, Timers: timers, TurnSeconds: turnSeconds, Started: now, Round: 1, Dice: []int{}, Messages: []Message{}}
	if err := json.Unmarshal(board, &g.Fields); err != nil {
		panic(err)
	}
	switch corner {
	case 0:
		g.Fields[20] = Field{Index: 20, Kind: "park", Name: "Парк", Description: "Место для отдыха. Вы ничего не платите и не получаете."}
	case 1:
		g.Fields[20] = Field{Index: 20, Kind: "roulette", Name: "Рулетка", Description: "От 1 до 5 патронов. Осечка приносит 1 000k за патрон, выстрел означает выбывание."}
	case 2:
		g.Fields[20].Description = "Отметьте грани кубика. Выигрыш от 6 000k до 1 000k при совпадении."
	case 3:
		g.Fields[20] = Field{Index: 20, Kind: "wormhole", Name: "Портал", Description: "Три направления бесплатно, каждое следующее — 500k. После открытия нужно выбрать клетку."}
	}
	for i := range g.Fields {
		f := &g.Fields[i]
		if f.Price > 0 {
			f.Mortgage = f.Price / 2
			f.Redeem = f.Price * 55 / 100
		}
	}
	for i := range players {
		p := &players[i]
		p.Balance = 15000
		p.PeakCapital = p.Balance
		p.Status = "active"
		p.Connected = true
		p.Team = i
		if teams {
			p.Team = i / 2
		}
	}
	g.begin(now)
	return g
}
func (g *State) Seat(uid int64) int {
	return slices.IndexFunc(g.Players, func(p Player) bool { return p.ID == uid })
}
func (g *State) Active(i int) bool {
	return i >= 0 && i < len(g.Players) && g.Players[i].Status == "active"
}
func (g *State) Actor() int {
	if g.Auction != nil {
		return g.Auction.Queue[0]
	}
	if g.Deal != nil {
		return g.Deal.To
	}
	return g.Turn
}
func (g *State) log(i int, s string, args ...any) {
	if g.simulation {
		return
	}
	g.Append(Message{Player: &i, Channel: "all", Text: fmt.Sprintf(s, args...)})
}
func (g *State) Append(m Message) {
	m.Version = g.Version + 1
	m.ID = rand.Text()
	g.Messages = append(g.Messages, m)
	if len(g.Messages) > 150 {
		g.Messages = g.Messages[1:]
	}
}

// Use the same asset valuation as the statistics panel, not the liquidation value.
func (g *State) Assets(i int) int {
	total := g.Players[i].Balance
	for _, f := range g.Fields {
		if f.Owner == nil || *f.Owner != i {
			continue
		}
		if f.Mortgaged {
			total += f.Mortgage
		} else {
			total += f.Price + f.Level*f.Cost
		}
	}
	return total
}
func (g *State) UpdatePeaks() {
	for i, p := range g.Players {
		g.Players[i].PeakCapital = max(15000, p.PeakCapital, g.Assets(i))
	}
}
func after(now time.Time, d time.Duration) *time.Time { t := now.Add(d); return &t }
func (g *State) phase(name string, now time.Time, d time.Duration) {
	g.Phase = name
	g.Deadline = nil
	g.Remaining = d
	if g.Timers || !g.Players[g.Actor()].Connected || g.automatic() {
		g.Deadline = after(now, d)
	}
}
func (g *State) automatic() bool {
	switch g.Phase {
	case "dice", "moving", "chance", "wheelResult":
		return true
	}
	return false
}
func (g *State) begin(now time.Time) {
	// A double grants a fresh construction allowance, not a mortgage turn.
	g.Built = nil
	g.Extra = false
	g.phase("roll", now, g.turnTime())
}
func (g *State) finish(now time.Time) {
	if g.Express && g.Active(g.Turn) {
		g.Express = false
		if g.Players[g.Turn].Jail == 0 && g.expressMove(now) {
			return
		}
	}
	g.Portal = nil
	g.Speed = ""
	g.Travel = 0
	g.Express = false
	g.PurchasePrice = 0
	g.Wheel = nil
	g.Payment = nil
	g.Chance = nil
	g.Auction = nil
	g.Deal = nil
	if g.Extra && g.Active(g.Turn) {
		g.log(g.Turn, "ходит ещё раз за дубль")
	} else {
		g.ageMortgages()
		g.Doubles = 0
		for {
			g.Turn = (g.Turn + 1) % len(g.Players)
			if g.Turn == 0 {
				g.Round++
			}
			if g.Active(g.Turn) {
				if g.Players[g.Turn].Skip {
					g.Players[g.Turn].Skip = false
					g.log(g.Turn, "пропускает ход")
					g.ageMortgages()
					continue
				}
				break
			}
		}
	}
	g.begin(now)
}
func (g *State) Connect(i int, connected bool, now time.Time) {
	if g.Players[i].Connected == connected {
		return
	}
	g.Players[i].Connected = connected
	if g.Active(i) && g.Phase != "finished" {
		if connected {
			g.log(i, "восстанавливает соединение")
		} else {
			g.log(i, "теряет соединение")
		}
	}
	if g.Timers || g.Phase == "finished" || g.automatic() || g.Actor() != i {
		return
	}
	if connected && g.Deadline != nil {
		g.Remaining = g.Deadline.Sub(now)
		g.Deadline = nil
	} else if !connected && g.Deadline == nil {
		g.Deadline = after(now, g.Remaining)
	}
}
func (g *State) random(n int) int {
	if g.draw != nil {
		return g.draw(n)
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(err)
	}
	return int(v.Int64())
}
func (g *State) jail() {
	p := &g.Players[g.Turn]
	if p.Bail {
		p.Bail = false
		g.log(g.Turn, "использует помощь адвоката")
		return
	}
	p.Position = 10
	p.Jail = 3
	g.Extra = false
	g.log(g.Turn, "отправляется в тюрьму")
}
func (g *State) resolve(now time.Time) {
	i := g.Turn
	p := &g.Players[i]
	a, b := g.Dice[0], g.Dice[1]
	if p.Jail > 0 {
		p.Jail--
		if a != b && p.Jail > 0 {
			g.log(i, "остаётся в тюрьме")
			g.finish(now)
			return
		}
		p.Jail = 0
		if a != b {
			g.chargeBank(500, "jail", "Выход из тюрьмы", now)
			return
		}
		g.log(i, "выходит из тюрьмы")
	} else if g.triple() {
		g.Extra = false
		g.Speed = "triple"
		for k := range g.Fields {
			g.Portal = append(g.Portal, k)
		}
		g.phase("speedChoice", now, g.choiceTime())
		return
	} else if a == b {
		g.Doubles++
		if g.Doubles == 3 {
			g.jail()
			g.finish(now)
			return
		}
		g.Extra = true
	}
	g.startMovement(now)
}
func (g *State) choiceTime() time.Duration {
	if !g.Timers {
		return g.turnTime()
	}
	return 10 * time.Second
}
func (g *State) startMovement(now time.Time) {
	steps := g.steps()
	if len(g.Dice) == 3 {
		switch g.Dice[2] {
		case 4, 5:
			g.Speed = "bus"
			for _, n := range []int{steps, g.Dice[0], g.Dice[1]} {
				k := (g.Players[g.Turn].Position + g.direction()*n + 40) % 40
				if !slices.Contains(g.Portal, k) {
					g.Portal = append(g.Portal, k)
				}
			}
			g.phase("speedChoice", now, g.choiceTime())
			return
		case 6:
			g.Express = true
			g.Speed = "express"
		}
	}
	g.move(steps, now)
}
func (g *State) land(now time.Time) {
	p := &g.Players[g.Turn]
	n := g.Travel
	if n == 0 {
		n = g.steps()
	}
	if p.Position+n >= 40 {
		p.Position = (p.Position + n) % 40
		if g.crossStart(now) {
			return
		}
	} else {
		p.Position = (p.Position + n + 40) % 40
	}
	g.visit(now)
}
func (g *State) visit(now time.Time) {
	i := g.Turn
	p := &g.Players[i]
	f := g.Fields[p.Position]
	g.log(i, "попадает на %s", f.Name)
	switch f.Kind {
	case "property":
		if f.Owner == nil {
			g.PurchasePrice = f.Price * (100 - p.Discount) / 100
			g.phase("buy", now, g.turnTime())
			return
		}
		if g.Players[*f.Owner].Team != p.Team && !f.Mortgaged {
			fee := g.Rate(f)
			if len(f.Multipliers) > 0 {
				fee *= g.steps()
			}
			if p.Shield > 0 {
				fee -= min(fee, p.Shield)
				p.Shield = 0
				if fee == 0 {
					break
				}
			}
			g.invoice(Payment{Index: f.Index, Owner: *f.Owner, Name: f.Name, Fee: fee}, now)
			return
		}
	case "police":
		g.jail()
	case "start":
		if g.ModeID == "retro" {
			break
		}
		p.Balance += 1000
		g.log(i, "останавливается на старте · +1,000k")
	case "tax":
		g.chargeBank(f.Tax, "tax", f.Name, now)
		return
	case "jackpot":
		g.phase("jackpot", now, g.turnTime())
		return
	case "bonus":
		p.Balance += f.Tax
		g.log(i, "получает бонус %dk", f.Tax)
	case "fine":
		g.chargeBank(f.Tax, "fine", f.Name, now)
		return
	case "chance":
		g.drawChance(now)
		return
	case "wormhole":
		g.phase("portalOffer", now, g.turnTime())
		return
	case "roulette":
		g.phase("roulette", now, g.turnTime())
		return
	}
	g.finish(now)
}
func (g *State) Expire(now time.Time) bool {
	if g.Phase == "finished" {
		return false
	}
	if g.EndsAt != nil && !now.Before(*g.EndsAt) && (g.Deadline == nil || !g.Deadline.Before(*g.EndsAt)) {
		g.finishTimed()
		return true
	}
	if g.Deadline == nil || now.Before(*g.Deadline) {
		return false
	}
	switch g.Phase {
	case "dice":
		g.resolve(now)
	case "moving":
		g.land(now)
	case "chance":
		g.resolveChance(now)
	case "speedChoice":
		if g.Speed == "bus" {
			g.choose(g.Portal[0], now)
		} else {
			g.choose(0, now)
		}
	case "wheelResult":
		g.endWheel(now)
	case "auction":
		g.bid(false, now)
	case "trade":
		g.log(g.Deal.To, "не отвечает на договор вовремя")
		g.Deal = nil
		g.phase("roll", now, g.TradeRemaining)
	default:
		g.Eliminate(g.Turn, "timeout", now)
	}
	return true
}
func (g *State) Eliminate(i int, status string, now time.Time) {
	if !g.Active(i) || g.Phase == "finished" {
		return
	}
	if g.Phase == "bankruptcy" && g.Turn == i {
		status = "bankrupt"
	}
	if g.Payment != nil && g.Payment.Owner != bank && g.Turn == i {
		creditor := &g.Players[g.Payment.Owner]
		creditor.Balance += g.Payment.Fee
		creditor.Score += g.Payment.Fee
		g.log(i, "выплачивает %dk игроку %s", g.Payment.Fee, creditor.Name)
	}
	p := &g.Players[i]
	p.Balance = 0
	p.Status = status
	p.Jail = 0
	switch status {
	case "surrendered":
		g.log(i, "сдаётся и выбывает из игры")
	case "timeout":
		g.log(i, "выбывает из игры: время хода истекло")
	case "shot":
		g.log(i, "выбывает в рулетке")
	default:
		g.log(i, "выбывает из игры: банкротство")
	}
	for k := range g.Fields {
		f := &g.Fields[k]
		if f.Owner != nil && *f.Owner == i {
			f.release()
		}
	}
	teams := map[int]bool{}
	for _, q := range g.Players {
		if q.Status == "active" {
			teams[q.Team] = true
		}
	}
	if len(teams) == 1 {
		for t := range teams {
			g.complete(now, []int{t})
		}
		return
	}
	// An off-turn bidder still owns their bid even if the initiator leaves.
	if (i == g.Turn && g.Auction == nil) || (g.Payment != nil && g.Payment.Owner == i) {
		g.finish(now)
		return
	}
	if g.Deal != nil && g.Deal.To == i {
		g.log(g.Turn, "возвращается к ходу: договор отменён")
		g.Deal = nil
		g.phase("roll", now, g.TradeRemaining)
	}
	if a := g.Auction; a != nil {
		if a.Leader != nil && *a.Leader == i {
			a.Leader = nil
			a.Price = g.Fields[a.Index].Price
		}
		if a.Queue[0] == i {
			g.bid(false, now)
		} else {
			a.Queue = slices.DeleteFunc(a.Queue, func(k int) bool { return k == i })
		}
	}
}
