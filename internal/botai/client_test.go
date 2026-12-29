package botai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"monopoly/internal/game"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestAIChatIsolation(t *testing.T) {
	g := game.New("private ID", make([]game.Player, 4), false, true, 0, 90, time.Now())
	g.Players[1].Name = "Бот 2"
	g.Players[1].BotModel = "ai/test"
	g.Players[0].Name = "secretName"
	a, b, c := 0, 1, 2
	g.Deal = &game.Trade{ID: "secretDeal", From: 0, To: 2, Give: game.Side{Cash: 11111}}
	g.Messages = []game.Message{
		{Player: &a, Channel: "team", Chat: true, Text: "secretTeam"},
		{Player: &a, Recipient: &c, Channel: "private", Chat: true, Text: "secretThird"},
		{Player: &c, Recipient: &b, Channel: "private", Chat: true, Text: "otherPartner"},
		{Player: &a, Recipient: &b, Channel: "private", Chat: true, Text: "offer"},
		{Player: &a, Channel: "all", Chat: true, Text: "publicNotAddressed"},
	}
	in := NewInput(g, b, nil, &Line{From: a, To: b, Channel: "private", Text: "question"}, time.Now())
	raw, _ := json.Marshal(in)
	if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "private ID") || in.Deal != nil || len(in.History) != 1 || in.History[0].Text != "offer" {
		t.Fatal("cross-channel leak")
	}
	if Recipient(g, g.Messages[3]) != 1 || Recipient(g, g.Messages[4]) != -1 {
		t.Fatal("wrong addressee")
	}
	if Recipient(g, game.Message{Chat: true, Channel: "all", Player: &b, Text: "@Бот 2: hello"}) != -1 {
		t.Fatal("bot loop")
	}
	g.Teams = true
	g.Players[1].Team = 0
	if Recipient(g, g.Messages[0]) != 1 {
		t.Fatal("teammate")
	}
}

func TestToolsAndTerms(t *testing.T) {
	g := game.New("private", make([]game.Player, 2), false, true, 0, 90, time.Now())
	g.Phase = "trade"
	g.Deal = &game.Trade{ID: "secret", From: 0, To: 1, Give: game.Side{Cash: 1800}, Receive: game.Side{Fields: []int{9}}}
	in := NewInput(g, 1, Options(g), nil, time.Now())
	q := Terms{To: 0, Give: g.Deal.Receive, Receive: g.Deal.Give}
	in.SetQuote(q, g.Deal)
	if !in.Matches {
		t.Fatal("quote not recognized")
	}
	q.Receive.Cash++
	in.SetQuote(q, g.Deal)
	if in.Matches {
		t.Fatal("wrong price")
	}
	c := New("test-token")
	answer := `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"function":{"name":"play","arguments":"{\"option\":0}"}}]}}],"usage":{"prompt_tokens":120,"completion_tokens":30}}`
	c.HTTP.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		if req.Header.Get("Authorization") != "Bearer test-token" || strings.Contains(string(raw), "secret") || !strings.Contains(string(raw), "youReceive") {
			t.Error("wrong wire payload")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(answer))}, nil
	})
	ans, usage, err := c.Ask(context.Background(), "test", in)
	if err != nil || usage.Input != 120 {
		t.Fatal(err)
	}
	act, err := in.Action(ans)
	if err != nil || act.Type != "accept" || act.TradeID != "secret" {
		t.Fatal(act, err)
	}
	invalid := 99
	if _, e := in.Action(Answer{Option: &invalid}); e == nil {
		t.Fatal("out of range option")
	}
	answer = `{"choices":[{"finish_reason":"length","message":{}}]}`
	if _, _, e := c.Ask(t.Context(), "test", in); e == nil {
		t.Fatal("truncated output")
	}
}
