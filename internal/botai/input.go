package botai

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"monopoly/internal/analysis"
	"monopoly/internal/game"
)

type Line struct {
	From    int    `json:"from"`
	To      int    `json:"to"`
	Channel string `json:"channel"`
	Text    string `json:"text"`
}
type Input struct {
	Quote       *Terms                 `json:"previousQuote,omitempty"`
	Matches     bool                   `json:"matchesQuote,omitempty"`
	Self        int                    `json:"self"`
	Mode        string                 `json:"mode"`
	Round       int                    `json:"round"`
	Turn        int                    `json:"turn"`
	Phase       string                 `json:"phase"`
	SecondsLeft int                    `json:"secondsLeft,omitempty"`
	Players     []analysis.PlayerFacts `json:"players"`
	Position    []object               `json:"position"`
	Legend      string                 `json:"legend"`
	Board       [][]any                `json:"board"`
	Deal        object                 `json:"deal,omitempty"`
	Auction     *game.Auction          `json:"auction,omitempty"`
	Payment     *game.Payment          `json:"payment,omitempty"`
	Purchase    int                    `json:"purchase,omitempty"`
	Choices     []object               `json:"choices,omitempty"`
	CanOffer    bool                   `json:"-"`
	History     []Line                 `json:"history,omitempty"`
	Chat        *Line                  `json:"replyTo,omitempty"`
	Memory      string                 `json:"memory,omitempty"`
	actions     []game.Action
}

func Options(g *game.State) []game.Action {
	i := g.Actor()
	var actions []game.Action
	for _, op := range g.Allowed(i) {
		switch op {
		case "surrender", "cancelTrade":
			continue
		case "accept", "decline":
			actions = append(actions, game.Action{Type: op, TradeID: g.Deal.ID})
		case "jump":
			for _, index := range g.Portal {
				actions = append(actions, game.Action{Type: op, Index: index})
			}
		case "spin":
			for n := 1; n <= 5; n++ {
				actions = append(actions, game.Action{Type: op, Bullets: n})
			}
		case "jackpot":
			for n := 1; n <= 6; n++ {
				actions = append(actions, game.Action{Type: op, Faces: []int{1, 2, 3, 4, 5, 6}[:n]})
			}
		case "propose":
			if g.Players[i].LastOfferRound == g.Round {
				continue
			}
			for j, p := range g.Players {
				if i != j && g.Active(j) && (p.Balance > 0 || g.Assets(j) > 0) && (g.Assets(i) > g.Players[i].Balance || g.Assets(j) > p.Balance) {
					actions = append(actions, game.Action{Type: op})
					break
				}
			}
		default:
			actions = append(actions, game.Action{Type: op})
		}
	}
	for k, f := range g.Fields {
		for _, op := range g.Options(i, f) {
			actions = append(actions, game.Action{Type: op, Index: k})
		}
	}
	return actions
}

func address(g *game.State, m game.Message, i int) bool {
	if m.Player == nil || !m.Chat {
		return false
	}
	switch m.Channel {
	case "private":
		return m.Recipient != nil && (*m.Recipient == i || *m.Player == i)
	case "team":
		return g.Teams && g.Players[*m.Player].Team == g.Players[i].Team
	case "all":
		first, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(m.Text)), ":")
		nick := "@" + strings.ToLower(g.Players[i].Name)
		return *m.Player == i || first == nick || strings.HasPrefix(first, nick+" ") || strings.HasPrefix(first, nick+",")
	}
	return false
}

// Only human players can trigger a paid reply. No spectator or bot loops.
func Recipient(g *game.State, m game.Message) int {
	if m.Player == nil || !g.Active(*m.Player) || g.Players[*m.Player].BotModel != "" {
		return -1
	}
	for i, p := range g.Players {
		if p.BotModel != "" && p.BotModel != "local/go" && g.Active(i) && address(g, m, i) {
			return i
		}
	}
	return -1
}

func NewInput(g *game.State, i int, actions []game.Action, chat *Line, now time.Time) Input {
	in := Input{Self: i, Mode: g.ModeID, Round: g.Round, Turn: g.Turn, Phase: g.Phase, Players: analysis.Facts(g), Chat: chat, actions: actions,
		Legend:  "board: [index,name,group,price,owner(null=free),level,mortgaged,rentOrMultiplier,buildCost] или [index,kind,tax]. spin: 1–5 патронов из 6, выбывание при выстреле, иначе +1000k за патрон. jackpot: n граней, выигрыш (7-n)*1000k. addDirection 500k. В timed выигрыш по активам.",
		Auction: g.Auction, Payment: g.Payment, Purchase: g.PurchasePrice}
	if g.EndsAt != nil {
		in.SecondsLeft = max(0, int(g.EndsAt.Sub(now).Seconds()))
	}
	for _, p := range g.Players {
		in.Position = append(in.Position, object{"at": p.Position, "status": p.Status, "jail": p.Jail, "shield": p.Shield, "discount": p.Discount, "reverse": p.Reverse, "skip": p.Skip})
	}
	for k, f := range g.Fields {
		if f.Price == 0 {
			in.Board = append(in.Board, []any{k, f.Kind, f.Tax})
			continue
		}
		in.Board = append(in.Board, []any{k, f.Name, f.Group, f.Price, f.Owner, f.Level, f.Mortgaged, g.Rate(f), f.Cost})
	}
	if d := g.Deal; d != nil && (i == d.From || i == d.To) {
		other := d.To
		if i == d.To {
			other = d.From
		}
		if chat == nil || chat.Channel == "private" && chat.From == other {
			give, receive := d.Receive, d.Give
			if d.From == i {
				give, receive = receive, give
			}
			in.Deal = object{"partner": other, "youGive": give, "youReceive": receive, "yourCashAfter": g.Players[i].Balance + receive.Cash - give.Cash}
			// Supply both post-trade holdings, not just the price: a deal may
			// create or break a monopoly on either side.
			after := g.Fork(func(int) int { return 0 })
			if after.Apply(d.To, game.Action{Type: "accept", TradeID: d.ID}, now) == nil {
				facts := analysis.Facts(after)
				in.Deal["yourPositionAfter"] = facts[i]
				in.Deal["partnerPositionAfter"] = facts[other]
				in.Deal["yourMonopoliesAfter"] = append([]string{}, facts[i].Monopolies...)
				in.Deal["partnerMonopoliesAfter"] = append([]string{}, facts[other].Monopolies...)
				var transfers []string
				for _, k := range append(slices.Clone(give.Fields), receive.Fields...) {
					f := after.Fields[k]
					owned, total := 0, 0
					for _, lot := range after.Fields {
						if lot.Group != f.Group {
							continue
						}
						total++
						if lot.Owner != nil && *lot.Owner == *f.Owner {
							owned++
						}
					}
					transfers = append(transfers, fmt.Sprintf("%s: игрок %d после сделки владеет %d из %d полей группы. Монополия: %t", f.Name, *f.Owner, owned, total, owned == total))
				}
				in.Deal["verifiedTransfers"] = transfers
			}
		}
	}
	for j, a := range actions {
		item := object{"option": j, "type": a.Type}
		switch a.Type {
		case "propose":
			in.CanOffer = true
		case "build", "sell", "mortgage", "redeem", "jump":
			item["field"] = a.Index
			f := g.Fields[a.Index]
			if a.Type == "build" {
				item["rentAfter"] = f.Rent[f.Level+1]
			}
		case "spin":
			item["bullets"] = a.Bullets
		case "jackpot":
			item["faces"] = a.Faces
		}
		in.Choices = append(in.Choices, item)
	}
	for j := len(g.Messages) - 1; j >= 0 && len(in.History) < 8; j-- {
		m := g.Messages[j]
		if !address(g, m, i) {
			continue
		}
		if chat == nil && g.Deal != nil && m.Channel == "private" && *m.Player != g.Deal.From && *m.Recipient != g.Deal.From {
			continue
		}
		if chat != nil {
			if m.Channel != chat.Channel {
				continue
			}
			if m.Channel == "private" && *m.Player != chat.From && *m.Recipient != chat.From {
				continue
			}
		}
		line := Line{From: *m.Player, To: i, Channel: m.Channel, Text: m.Text}
		if m.Recipient != nil {
			line.To = *m.Recipient
		}
		if chat != nil && line == *chat && len(in.History) == 0 {
			continue
		}
		in.History = append(in.History, line)
	}
	slices.Reverse(in.History)
	return in
}

func (in Input) Action(ans Answer) (game.Action, error) {
	if in.Chat != nil || ans.Option == nil || *ans.Option < 0 || *ans.Option >= len(in.actions) {
		return game.Action{}, errors.New("invalid option")
	}
	a := in.actions[*ans.Option]
	if a.Type == "propose" {
		if ans.Offer == nil {
			return game.Action{}, errors.New("missing terms")
		}
		o := ans.Offer
		if len(o.Give.Fields)+len(o.Receive.Fields) == 0 {
			return game.Action{}, errors.New("no property")
		}
		a.To = &o.To
		a.Give = o.Give
		a.Receive = o.Receive
	} else if ans.Offer != nil {
		return game.Action{}, fmt.Errorf("terms outside proposal")
	}
	return a, nil
}
func (in *Input) SetQuote(q Terms, d *game.Trade) {
	in.Quote = &q
	if d == nil || d.From != q.To || d.To != in.Self {
		return
	}
	same := func(a, b game.Side) bool {
		return a.Cash == b.Cash && slices.Equal(slices.Sorted(slices.Values(a.Fields)), slices.Sorted(slices.Values(b.Fields)))
	}
	in.Matches = same(q.Give, d.Receive) && same(q.Receive, d.Give)
	if in.Matches {
		// Earlier bargaining text is superseded by both matching structured offers.
		in.History = nil
	}
}
