package lobby

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"monopoly/internal/accounts"
	"monopoly/internal/botai"
	"monopoly/internal/game"
)

func TestBotRoom(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires TEST_DATABASE_URL")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	if _, err = accounts.New(ctx, db, false, nil); err != nil {
		t.Fatal(err)
	}
	var users [2]int64
	for i := range users {
		nick := "BotTest" + rand.Text()[:8]
		if err = db.QueryRow("INSERT INTO accounts(nick,nick_key) VALUES($1,lower($1)) RETURNING id", nick).Scan(&users[i]); err != nil {
			t.Fatal(err)
		}
		defer db.Exec("DELETE FROM accounts WHERE id=$1", users[i])
	}
	t.Setenv("APIMIRA_API_KEY", "")
	var who int
	api, err := New(ctx, db, func(*http.Request) (int64, error) { return users[who], nil })
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	api.Routes(mux)
	call := func(user int, method, path string, body any, code int) []byte {
		t.Helper()
		who = user
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(encode(body))))
		if w.Code != code {
			t.Fatalf("%s %s: got %d: %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	var room Room
	update := func(b []byte) {
		t.Helper()
		room = Room{}
		if e := json.Unmarshal(b, &room); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("APIMIRA_API_KEY", "test-secret")
	t.Setenv("APIMIRA_MODEL_IDS", "openai/gpt-6-luna")
	catalog := string(call(0, "GET", "bots/models", nil, 200))
	if strings.Contains(catalog, "test-secret") || !strings.Contains(catalog, localModel) {
		t.Fatal(catalog)
	}
	create := func(n int, teams, auto bool) {
		update(call(0, "POST", "rooms", map[string]any{"settings": Settings{Players: n, Teams: teams, Autostart: auto, TurnSeconds: 75}}, 201))
	}
	bots := func() string { return "rooms/" + room.ID + "/bots" }
	add := func(seat int) map[string]any {
		return map[string]any{"seat": seat, "modelId": localModel, "revision": room.Revision}
	}
	create(5, false, false)
	call(1, "POST", bots(), add(1), 403)
	call(0, "POST", bots(), map[string]any{"seat": 1, "modelId": "openai/gpt-6-luna", "revision": room.Revision}, 400)
	stale := add(4)
	update(call(0, "POST", bots(), stale, 200))
	if room.Players[1].BotID == "" || room.Players[4].Slot != "join" {
		t.Fatal(room)
	}
	call(0, "POST", bots(), stale, 409)
	call(1, "POST", "rooms/"+room.ID+"/join", map[string]int{"seat": 1}, 409)
	update(call(1, "POST", "rooms/"+room.ID+"/join", map[string]int{"seat": 4}, 200))
	if room.Players[2].ID != users[1] {
		t.Fatal(room)
	}
	call(1, "DELETE", bots()+"/"+room.Players[1].BotID, nil, 403)
	update(call(0, "DELETE", bots()+"/"+room.Players[1].BotID, nil, 200))
	if room.Players[1].ID != users[1] {
		t.Fatal(room)
	}
	call(0, "DELETE", "rooms/"+room.ID, nil, 204)
	create(4, true, false)
	update(call(0, "POST", bots(), add(3), 200))
	if room.Players[1].Slot != "join" || room.Players[2].Slot != "vs" || room.Players[3].BotID == "" {
		t.Fatal(room)
	}
	first := room.Players[3].BotID
	update(call(0, "POST", bots(), add(3), 200))
	second := room.Players[4].BotID
	update(call(0, "DELETE", bots()+"/"+first, nil, 200))
	if room.Players[3].BotID != second || room.Players[1].Slot != "join" {
		t.Fatal(room)
	}
	call(0, "DELETE", "rooms/"+room.ID, nil, 204)

	create(2, false, true)
	id := room.ID
	defer func() {
		for _, table := range []string{"game_receipts", "match_results", "games", "seats"} {
			db.Exec("DELETE FROM "+table+" WHERE room_id=$1", id)
		}
		db.Exec("DELETE FROM rooms WHERE id=$1", id)
	}()
	update(call(0, "POST", bots(), add(1), 200))
	if room.Status != "started" {
		t.Fatal(room)
	}
	call(0, "DELETE", bots()+"/"+room.Players[1].BotID, nil, 409)
	command := func(version int64, a game.Action) {
		call(0, "POST", "tables/"+id+"/commands", map[string]any{"commandId": fmt.Sprintf("12345678-9abc-4def-8123-%012d", version), "expectedVersion": version, "action": a}, 200)
	}
	target := 1
	command(1, game.Action{Type: "propose", To: &target, Give: game.Side{Cash: 500}, Receive: game.Side{Cash: 300}})
	tickBot(t, ctx, db, api, id)
	g, e := readGame(ctx, db, id, false)
	if e != nil || g.Version != 3 || g.Players[1].Balance != 15200 || !g.Players[1].Connected {
		t.Fatal(g, e)
	}
	// Advance a persisted position to a bot roll with no human SSE present.
	g.Turn = 1
	g.Started = time.Now().Add(-30 * time.Second)
	if _, err = db.Exec("UPDATE games SET state=$2 WHERE room_id=$1", id, encode(g)); err != nil {
		t.Fatal(err)
	}
	fresh, err := New(ctx, db, api.session)
	if err != nil {
		t.Fatal(err)
	}
	tickBot(t, ctx, db, fresh, id)
	g, e = readGame(ctx, db, id, false)
	if e != nil || !g.Players[1].Connected || g.Phase != "dice" || g.Version != 4 {
		t.Fatal(g, e)
	}
	command(4, game.Action{Type: "surrender"})
	var count int
	if err = db.QueryRow("SELECT count(*) FROM match_results WHERE room_id=$1", id).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	var frames []replayFrame
	if err = json.Unmarshal(call(0, "GET", "tables/"+id+"/replay", nil, 200), &frames); err != nil || len(frames) != 5 || frames[2].Action != "accept" || frames[3].Action != "roll" || frames[3].Players[1].BotModel != localModel {
		t.Fatal("bot replay", err, len(frames))
	}
	t.Run("ai", func(t *testing.T) {
		api.ai = botai.New("test-only")
		started, release := make(chan struct{}), make(chan struct{})
		api.ai.HTTP.Transport = fakeTransport(func(req *http.Request) (*http.Response, error) {
			data, _ := io.ReadAll(req.Body)
			content := `{"message":"Предложи обмен"}`
			if !strings.Contains(string(data), "replyTo") {
				close(started)
				select {
				case <-release:
				case <-req.Context().Done():
					return nil, req.Context().Err()
				}
				content = `{"option":0,"memory":"note"}`
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"content": content}}}})))}, nil
		})
		create(2, false, true)
		aiID := room.ID
		defer func() {
			for _, table := range []string{"game_receipts", "match_results", "games", "seats"} {
				db.Exec("DELETE FROM "+table+" WHERE room_id=$1", aiID)
			}
			db.Exec("DELETE FROM rooms WHERE id=$1", aiID)
		}()
		req := add(1)
		req["modelId"] = "openai/gpt-6-luna"
		update(call(0, "POST", bots(), req, 200))
		path := "tables/" + aiID
		call(0, "POST", path+"/messages", chatInput{Channel: "private", Recipient: &target, Text: "Обмен?"}, 201)
		select {
		case j := <-api.chatJobs:
			if e := api.reply(ctx, j); e != nil {
				t.Fatal(e)
			}
		default:
			t.Fatal("missing reply job")
		}
		cmd := func(version int64, a game.Action) {
			call(0, "POST", path+"/commands", map[string]any{"commandId": fmt.Sprintf("12345678-9abc-4def-8123-%012d", version), "expectedVersion": version, "action": a}, 200)
		}
		g, e := readGame(ctx, db, aiID, false)
		if e != nil || len(g.Messages) != 2 || g.Messages[1].Text != "Предложи обмен" || len(project(g, -1).Messages) != 0 {
			t.Fatal("private message", e)
		}
		cmd(3, game.Action{Type: "propose", To: &target, Give: game.Side{Cash: 500}, Receive: game.Side{Cash: 300}})
		tickBot(t, ctx, db, api, aiID)
		select {
		case <-started:
		case <-time.After(4 * time.Second):
			t.Fatal("API did not start")
		}
		g, e = readGame(ctx, db, aiID, false)
		if e != nil || g.Deal == nil {
			t.Fatal("missing deal", e)
		}
		cmd(4, game.Action{Type: "cancelTrade", TradeID: g.Deal.ID})
		close(release)
		deadline := time.Now().Add(4 * time.Second)
		for len(api.aiSlots) != 0 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond * 10)
		}
		g, e = readGame(ctx, db, aiID, false)
		if e != nil || len(api.aiSlots) != 0 || g.Version != 5 || g.Players[0].Balance != 15000 {
			t.Fatal("late answer applied", e)
		}
		t.Setenv("APIMIRA_MATCH_CALLS", "0")
		cmd(5, game.Action{Type: "propose", To: &target, Give: game.Side{Cash: 500}, Receive: game.Side{Cash: 300}})
		tickBot(t, ctx, db, api, aiID)
		deadline = time.Now().Add(4 * time.Second)
		for len(api.aiSlots) != 0 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond * 10)
		}
		g, e = readGame(ctx, db, aiID, false)
		if e != nil || g.Version != 7 || g.Players[1].Balance != 15200 {
			t.Fatal("fallback failed", e)
		}
		cmd(7, game.Action{Type: "surrender"})
	})
}

type fakeTransport func(*http.Request) (*http.Response, error)

func (fn fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func tickBot(t *testing.T, ctx context.Context, db *sql.DB, api *API, id string) {
	t.Helper()
	if _, err := db.Exec("UPDATE games SET next_check=now()-interval '1 day' WHERE room_id=$1", id); err != nil {
		t.Fatal(err)
	}
	if err := api.check(ctx); err != nil {
		t.Fatal(err)
	}
}
