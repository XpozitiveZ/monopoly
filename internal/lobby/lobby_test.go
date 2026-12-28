package lobby

import (
	"bufio"
	"bytes"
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
	"monopoly/internal/analysis"
	"monopoly/internal/game"
)

// Use a dedicated test database: no production sessions or mail transport.
func TestLobbyToGame(t *testing.T) {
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
	auth, err := accounts.New(ctx, db, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	api, err := New(ctx, db, auth.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if err = api.Listen(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	api.Routes(mux)
	mux.Handle("/api/v1/", auth.Handler())
	server := httptest.NewServer(mux)
	defer server.Close()
	cookies := []*http.Cookie{}
	var names []string
	call := func(who int, method, path string, body any, code int) []byte {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+"/api/v1/"+path, bytes.NewBufferString(encode(body)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if who >= 0 {
			req.AddCookie(cookies[who])
		}
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		if res.StatusCode != code {
			t.Fatalf("%s: %d %s", path, res.StatusCode, data)
		}
		if who < 0 && len(res.Cookies()) > 0 {
			cookies = append(cookies, res.Cookies()[0])
		}
		return data
	}
	for range 4 {
		nick := "Test" + rand.Text()[:12]
		names = append(names, nick)
		call(-1, "POST", "auth/register", map[string]any{"nick": nick, "email": nick + "@example.org", "password": "testing-only", "passwordRetype": "testing-only", "accepted": true}, 200)
		defer db.Exec("DELETE FROM accounts WHERE nick=$1", nick)
	}
	call(0, "POST", "messages/"+names[1], map[string]string{"text": "private hello"}, 204)
	alerts := func(i int) string { return string(call(i, "GET", "notifications", nil, 200)) }
	call(-1, "GET", "notifications", nil, 401)
	if !strings.Contains(alerts(1), "private hello") || strings.Contains(alerts(2), "private hello") {
		t.Fatal("notification privacy")
	}
	if !bytes.Contains(call(1, "GET", "messages", nil, 200), []byte("private hello")) || bytes.Contains(call(2, "GET", "messages/"+names[0], nil, 200), []byte("private hello")) {
		t.Fatal("DM privacy")
	}
	call(1, "POST", "messages/"+names[0]+"/read", map[string]int{"through": 1000000000}, 204)
	if strings.Contains(alerts(1), "private hello") {
		t.Fatal("read message still visible")
	}
	call(1, "PUT", "blocks/"+names[0], nil, 204)
	call(0, "POST", "messages/"+names[1], map[string]string{"text": "blocked"}, 403)
	call(1, "DELETE", "blocks/"+names[0], nil, 204)
	s := Settings{Players: 2, Private: true, Timers: true, TurnSeconds: 30}
	var room Room
	call(0, "POST", "rooms", map[string]any{"modeId": "rearrange-v3", "submode": 2, "settings": Settings{Players: 4, Teams: true, TurnSeconds: 75}}, 400)
	if err = json.Unmarshal(call(0, "POST", "rooms", map[string]any{"settings": map[string]int{"players": 2}}, 201), &room); err != nil || room.Settings.TurnSeconds != 90 {
		t.Fatal("regular default timer", err, room.Settings)
	}
	call(0, "DELETE", "rooms/"+room.ID, nil, 204)
	if err = json.Unmarshal(call(0, "POST", "rooms", map[string]any{"settings": s}, 201), &room); err != nil {
		t.Fatal(err)
	}
	id := room.ID
	code := room.Code
	if len(code) != 4 || strings.Trim(code, alphabet) != "" {
		t.Fatal("invalid join code", code)
	}
	byCode := "rooms/join-by-code"
	input := map[string]string{"code": strings.ToLower(code)}
	call(-1, "POST", byCode, input, 401)
	call(1, "POST", byCode, map[string]string{"code": "ABC!"}, 400)
	if bytes.Contains(call(1, "GET", "rooms/"+id, nil, 200), []byte(`"code":`)) {
		t.Fatal("join code leaked")
	}
	defer func() {
		for _, table := range []string{"presence", "game_receipts", "games", "seats"} {
			db.Exec("DELETE FROM "+table+" WHERE room_id=$1", id)
		}
		db.Exec("DELETE FROM rooms WHERE id=$1", id)
	}()
	if bytes.Contains(call(1, "GET", "rooms", nil, 200), []byte(id)) {
		t.Fatal("private room leaked")
	}
	call(1, "POST", "friends/"+names[0], struct{}{}, 204)
	call(1, "POST", "friends/"+names[0], struct{}{}, 204)
	if strings.Count(alerts(0), names[1]) != 1 {
		t.Fatal("expected one request")
	}
	if bytes.Contains(call(1, "GET", "rooms", nil, 200), []byte(id)) {
		t.Fatal("unconfirmed request revealed room")
	}
	if !bytes.Contains(call(0, "GET", "profiles/"+names[0], nil, 200), []byte(names[1])) {
		t.Fatal("missing incoming request")
	}
	if bytes.Contains(call(2, "GET", "profiles/"+names[0], nil, 200), []byte(names[1])) {
		t.Fatal("private request leaked")
	}
	if !bytes.Contains(call(1, "GET", "profiles/"+names[1], nil, 200), []byte(names[0])) {
		t.Fatal("missing outgoing request")
	}
	if bytes.Contains(call(2, "GET", "profiles/"+names[1], nil, 200), []byte(names[0])) {
		t.Fatal("outgoing request leaked")
	}
	call(1, "DELETE", "friends/"+names[0]+"?request=outgoing", nil, 204)
	call(0, "POST", "friends/"+names[1]+"?request=incoming", struct{}{}, 204)
	if bytes.Contains(call(1, "GET", "profiles/"+names[1], nil, 200), []byte(names[0])) {
		t.Fatal("cancelled request still visible")
	}
	call(1, "POST", "friends/"+names[0], struct{}{}, 204)
	call(0, "DELETE", "friends/"+names[1]+"?request=incoming", nil, 204)
	if bytes.Contains(call(1, "GET", "profiles/"+names[1], nil, 200), []byte(names[0])) {
		t.Fatal("declined request still visible")
	}
	call(1, "POST", "friends/"+names[0], struct{}{}, 204)
	call(0, "POST", "friends/"+names[1]+"?request=incoming", struct{}{}, 204)
	call(1, "DELETE", "friends/"+names[0]+"?request=outgoing", nil, 204)
	if !bytes.Contains(call(1, "GET", "rooms", nil, 200), []byte(id)) {
		t.Fatal("friend cannot see room")
	}
	if bytes.Contains(call(2, "GET", "rooms", nil, 200), []byte(id)) {
		t.Fatal("private room visible to stranger")
	}
	call(1, "DELETE", "friends/"+names[0], nil, 204)
	if bytes.Contains(call(1, "GET", "rooms", nil, 200), []byte(id)) {
		t.Fatal("former friend sees room")
	}
	call(1, "GET", "rooms/"+id, nil, 200)
	if room.Settings.TurnSeconds != 30 {
		t.Fatal("creation lost turn time")
	}
	s.TurnSeconds = 16
	call(0, "PUT", "rooms/"+id, s, 400)
	s.TurnSeconds = 45
	call(0, "PUT", "rooms/"+id, s, 200)
	if err = json.Unmarshal(call(1, "GET", "rooms/"+id, nil, 200), &room); err != nil || room.Settings.TurnSeconds != 45 {
		t.Fatal("room timer not updated", err)
	}
	call(0, "POST", "rooms/"+id+"/start", s, 409)
	var joined Room
	if err = json.Unmarshal(call(1, "POST", byCode, input, 200), &joined); err != nil || joined.ID != id || joined.Code != code || joined.Players[1].Nick != names[1] {
		t.Fatal("join by code", err, joined)
	}
	call(2, "POST", byCode, input, 409)
	call(1, "POST", "rooms/"+id+"/leave", struct{}{}, 204)
	call(1, "POST", "rooms/"+id+"/join", map[string]int{"seat": 1}, 200)
	call(2, "POST", "rooms/"+id+"/join", map[string]int{"seat": 1}, 409)
	call(1, "POST", "rooms/"+id+"/start", s, 403)
	call(1, "GET", "rooms/recent-start", nil, 204)
	call(0, "POST", "rooms/"+id+"/start", s, 200)
	call(2, "POST", byCode, input, 404)
	if !strings.Contains(alerts(1), id) || strings.Contains(alerts(2), id) || strings.Contains(alerts(0), "friend") {
		t.Fatal("incorrect game or friend notification")
	}
	if !bytes.Contains(call(1, "GET", "rooms/recent-start", nil, 200), []byte(id)) {
		t.Fatal("participant missed game start")
	}
	call(2, "GET", "rooms/recent-start", nil, 204)
	path := "tables/" + id
	go api.liveOdds.run(ctx)
	call(0, "POST", path+"/analysis", struct{}{}, 404)
	watchCtx, stopWatch := context.WithTimeout(ctx, 8*time.Second)
	defer stopWatch()
	watchReq, _ := http.NewRequestWithContext(watchCtx, "GET", server.URL+"/api/v1/"+path+"/events?watch=1", nil)
	watchReq.AddCookie(cookies[2])
	watchResp, e := server.Client().Do(watchReq)
	if e != nil {
		t.Fatal(e)
	}
	sse := bufio.NewScanner(watchResp.Body)
	found := false
	for sse.Scan() {
		if sse.Text() == "event: analysis" && sse.Scan() {
			found = strings.Contains(sse.Text(), `"completed":128`) && strings.Contains(sse.Text(), `"version":1`)
			break
		}
	}
	watchResp.Body.Close()
	stopWatch()
	if !found {
		t.Fatal("no spectator forecast", sse.Err())
	}
	call(0, "GET", path+"/replay", nil, 404)
	var history []summary
	if err = json.Unmarshal(call(1, "GET", "history/"+names[0], nil, 200), &history); err != nil || len(history) != 1 || history[0].Ended != nil || history[0].Replay {
		t.Fatal("missing live match", history, err)
	}
	if bytes.Contains(call(2, "GET", "history/"+names[0], nil, 200), []byte(id)) {
		t.Fatal("private active game leaked")
	}
	var started view
	if err = json.Unmarshal(call(1, "GET", path, nil, 200), &started); err != nil || started.TurnSeconds != 45 || started.Deadline.Sub(started.Started) != 45*time.Second {
		t.Fatal("wrong turn deadline", err)
	}
	call(2, "GET", path, nil, 403)
	if bytes.Contains(call(2, "GET", "tables", nil, 200), []byte(id)) {
		t.Fatal("unlisted game leaked")
	}
	if !bytes.Contains(call(0, "GET", "tables", nil, 200), []byte(id)) {
		t.Fatal("missing active game")
	}
	var spectator view
	if err = json.Unmarshal(call(2, "GET", path+"?watch=1", nil, 200), &spectator); err != nil || spectator.Self != -1 || len(spectator.Allowed) > 0 || len(spectator.Options) > 0 {
		t.Fatal("invalid viewer permissions", err)
	}
	call(2, "POST", path+"/messages?watch=1", chatInput{Channel: "team", Text: "hidden"}, 403)
	call(2, "POST", path+"/commands?watch=1", command{ID: "342c3d76-5eb4-4898-9d82-fdaee31ad847", Version: 1, Action: game.Action{Type: "roll"}}, 403)
	for range 2 {
		if _, err = api.touch(ctx, id, spectator.AccountID); err != nil {
			t.Fatal(err)
		}
	}
	if err = json.Unmarshal(call(0, "GET", path, nil, 200), &started); err != nil || len(started.Viewers) != 1 || started.Viewers[0] != names[2] {
		t.Fatal("viewer roster", err, started.Viewers)
	}
	streamCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(streamCtx, "GET", server.URL+"/api/v1/"+path+"/events", nil)
	req.AddCookie(cookies[1])
	res, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	scanner := bufio.NewScanner(res.Body)
	read := func() view {
		t.Helper()
		for scanner.Scan() {
			if scanner.Text() == "event: analysis" {
				t.Fatal("player received spectator analysis")
			}
			if data, ok := strings.CutPrefix(scanner.Text(), "data: "); ok {
				var v view
				if err := json.Unmarshal([]byte(data), &v); err != nil {
					t.Fatal(err)
				}
				if v.Version > 0 {
					return v
				}
			}
		}
		t.Fatalf("SSE ended: %v", scanner.Err())
		return view{}
	}
	if v := read(); v.Self != 1 || v.Version != 1 {
		t.Fatal(v.Self, v.Version)
	}
	call(1, "GET", "rooms/recent-start", nil, 204)
	call(0, "GET", "rooms/recent-start", nil, 200)
	cmd := command{ID: "342c3d76-5eb4-4898-9d82-fdaee31ad847", Version: 1, Action: game.Action{Type: "roll"}}
	call(1, "POST", path+"/commands", cmd, 409)
	first := call(0, "POST", path+"/commands", cmd, 200)
	call(0, "POST", path+"/commands", cmd, 200)
	cmd.ID = "442c3d76-5eb4-4898-9d82-fdaee31ad847"
	call(0, "POST", path+"/commands", cmd, 409)
	peer := read()
	var own view
	if err = json.Unmarshal(first, &own); err != nil {
		t.Fatal(err)
	}
	if peer.Version != 2 || peer.Phase != "dice" || fmt.Sprint(peer.Dice) != fmt.Sprint(own.Dice) {
		t.Fatal("different roll or duplicate execution")
	}
	res.Body.Close()
	// A fresh instance sees the same persisted state and rejects replay.
	fresh, err := New(ctx, db, auth.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	state, err := readGame(ctx, fresh.db, id, false)
	if err != nil || state.Version != 2 || state.Deadline == nil {
		t.Fatal("missing snapshot", err)
	}
	if _, err = db.Exec(`UPDATE games SET state=jsonb_set(state,'{started}',to_jsonb(now()-interval '16 seconds')) WHERE room_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	call(0, "GET", "rooms/recent-start", nil, 204)
	call(0, "POST", path+"/messages", chatInput{Channel: "all", Text: "not for replay"}, 201)
	cmd.Version = 3
	cmd.Action.Type = "surrender"
	call(1, "POST", path+"/commands", cmd, 200)
	if err = json.Unmarshal(call(0, "GET", path, nil, 200), &own); err != nil || own.Phase != "finished" || *own.Winner != 0 {
		t.Fatal("winner", err)
	}
	call(2, "GET", path+"?watch=1", nil, 403)
	call(2, "GET", path+"/replay", nil, 404)
	call(2, "POST", path+"/analysis", struct{}{}, 404)
	var report struct {
		Ready, Total int
		Cursor       int64
		Frames       []frameEvaluation
	}
	if err = json.Unmarshal(call(0, "POST", path+"/analysis", map[string]int{"focus": 4}, 200), &report); err != nil || report.Total != 3 || report.Ready != 0 {
		t.Fatal(err, report)
	}
	if err = api.computeFrame(ctx); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(call(0, "POST", path+"/analysis", struct{}{}, 200), &report); err != nil || report.Ready != 1 || len(report.Frames) != 1 || report.Frames[0].Version != 4 || report.Frames[0].Forecast == nil || report.Frames[0].Forecast.Teams[0].Share != 1 {
		t.Fatal(err, report)
	}
	if err = api.computeFrame(ctx); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(call(1, "POST", path+"/analysis", map[string]int64{"after": report.Cursor}, 200), &report); err != nil || report.Ready != 2 || len(report.Frames) != 1 || report.Frames[0].Forecast == nil {
		t.Fatal(err, report)
	}
	if data, _, e := CalibrationData(ctx, db, "regular", 1, 100, analysis.Config{Runs: 4}); e != nil || len(data) == 0 {
		t.Fatal("calibration", e, len(data))
	}
	var frames []replayFrame
	if err = json.Unmarshal(call(0, "GET", path+"/replay", nil, 200), &frames); err != nil || len(frames) != 3 || len(frames[0].Fields) != 40 || frames[1].Phase != "dice" || frames[2].Phase != "finished" {
		t.Fatal("invalid replay", len(frames), err)
	}
	if frames[1].Action != "roll" || frames[1].Actor == nil || *frames[1].Actor != 0 || strings.Contains(encode(frames), "not for replay") {
		t.Fatal("incorrect command or chat leaked")
	}
	if err = json.Unmarshal(call(1, "GET", "history/"+names[0], nil, 200), &history); err != nil || len(history) != 1 || history[0].Ended == nil || !history[0].Replay {
		t.Fatal("missing completed game", err)
	}
	if strings.Contains(alerts(0), id) {
		t.Fatal("finished game still visible")
	}
	var stats struct{ Matches, Wins, PeakCapital int }
	if err = json.Unmarshal(call(0, "GET", "profiles/"+names[0], nil, 200), &stats); err != nil || stats.Matches != 1 || stats.Wins != 1 || stats.PeakCapital < 15000 {
		t.Fatal("profile stats", err, stats)
	}
	if !bytes.Contains(call(0, "GET", "history/"+names[0], nil, 200), []byte(id)) {
		t.Fatal("missing history")
	}
	if bytes.Contains(call(2, "GET", "history/"+names[0], nil, 200), []byte(id)) {
		t.Fatal("private history leaked")
	}
	if bytes.Contains(call(2, "GET", "leaderboard", nil, 200), []byte(names[0])) {
		t.Fatal("private match in public leaderboard")
	}
	if len(call(0, "GET", path+"/history", nil, 200)) < 10 {
		t.Fatal("empty journal")
	}
	if len(call(2, "GET", path+"/history", nil, 200)) > 3 {
		t.Fatal("private journal leaked")
	}
	call(0, "POST", "matchmaking", struct{}{}, 200)
	call(0, "GET", "matchmaking", nil, 200)
	call(0, "DELETE", "matchmaking", nil, 204)
	call(0, "POST", "matchmaking", struct{}{}, 200)
	for _, i := range []int{2, 3} {
		if !strings.Contains(string(call(i, "POST", "matchmaking", struct{}{}, 200)), "true") {
			t.Fatal("premature match")
		}
	}
	var pair struct{ RoomID string }
	if err = json.Unmarshal(call(1, "POST", "matchmaking", struct{}{}, 200), &pair); err != nil || pair.RoomID == "" {
		t.Fatal("no ranked game", err)
	}
	defer func() {
		for _, table := range []string{"game_receipts", "games", "seats"} {
			db.Exec("DELETE FROM "+table+" WHERE room_id=$1", pair.RoomID)
		}
		db.Exec("DELETE FROM rooms WHERE id=$1", pair.RoomID)
	}()
	path = "tables/" + pair.RoomID
	ranked, err := readGame(ctx, db, pair.RoomID, false)
	if err != nil {
		t.Fatal(err)
	}
	seatUser := func(seat int) int {
		for i, nick := range names {
			if ranked.Players[seat].Name == nick {
				return i
			}
		}
		t.Fatal("unknown player")
		return -1
	}
	to := 1
	proposal := command{ID: "772c3d76-5eb4-4898-9d82-fdaee31ad847", Version: 1, Action: game.Action{Type: "propose", To: &to, Give: game.Side{Cash: 450}, Receive: game.Side{Cash: 225}}}
	var offered view
	if err = json.Unmarshal(call(seatUser(0), "POST", path+"/commands", proposal, 200), &offered); err != nil || offered.Deal == nil {
		t.Fatal("missing offer", err)
	}
	if bytes.Contains(call(seatUser(2), "GET", path, nil, 200), []byte(offered.Deal.ID)) {
		t.Fatal("live trade leaked")
	}
	proposal = command{ID: "882c3d76-5eb4-4898-9d82-fdaee31ad847", Version: 2, Action: game.Action{Type: "accept", TradeID: offered.Deal.ID}}
	call(seatUser(1), "POST", path+"/commands", proposal, 200)
	cmd.Version = 3
	for _, i := range []int{2, 3} {
		call(i, "POST", path+"/commands", cmd, 200)
		cmd.Version++
	}
	call(1, "POST", path+"/commands", cmd, 200)
	call(1, "POST", path+"/commands", cmd, 200)
	var rated struct{ Rating int }
	if err = json.Unmarshal(call(1, "GET", path+"/replay", nil, 200), &frames); err != nil || len(frames) != 6 || frames[0].Action != "start" || frames[5].Action != "surrender" {
		t.Fatal("ranked replay", err)
	}
	if frames[1].Self != -1 || frames[1].Deal == nil || frames[1].Deal.Give.Cash != 450 || frames[2].Deal != nil || frames[2].Players[1].Balance != 15225 {
		t.Fatal("incorrect replay terms or transfer")
	}
	if err = json.Unmarshal(call(0, "GET", "profiles/"+names[0], nil, 200), &rated); err != nil || rated.Rating != 1230 {
		t.Fatal("wrong rating", err, rated)
	}
	var top []struct {
		Nick                  string
		Rating, Wins, Matches int
	}
	if err = json.Unmarshal(call(-1, "GET", "leaderboard", nil, 200), &top); err != nil ||
		len(top) < 4 || top[3].Rating != 1190 || top[0].Nick != names[0] || top[0].Rating != 1230 || top[0].Wins != 1 || top[0].Matches != 1 {
		t.Fatal("ranked leaderboard", err, top)
	}
	call(-1, "GET", "leaderboard?by=invalid", nil, 400)
}
func TestTimedDurations(t *testing.T) {
	for _, minutes := range []int{15, 30, 45, 60, 90, 120, 150, 180, 0, 75, 181} {
		s := Settings{ModeID: "timed", Minutes: minutes, Players: 2, TurnSeconds: 75}
		if (s.validate() == nil) != (minutes != 0 && minutes != 75 && minutes != 181) {
			t.Errorf("duration %d", minutes)
		}
	}
}

func TestPrivateMessages(t *testing.T) {
	g := game.New("id", make([]game.Player, 4), true, false, 0, game.DefaultTurnSeconds, time.Now())
	a, b := 0, 1
	g.Append(game.Message{Player: &a, Channel: "team"})
	g.Append(game.Message{Player: &a, Recipient: &b, Channel: "private"})
	if len(project(g, 1).Messages) != 2 || len(project(g, 2).Messages) != 0 || len(project(g, -1).Messages) != 0 {
		t.Fatal("private message visibility")
	}
}

func TestLiveDealVisibility(t *testing.T) {
	g := game.New("id", make([]game.Player, 4), true, false, 0, game.DefaultTurnSeconds, time.Now())
	g.Deal = &game.Trade{ID: "private-id", From: 0, To: 2, Give: game.Side{Cash: 450, Fields: []int{3}}}
	for _, seat := range []int{-1, 1, 3} {
		v := project(g, seat)
		if v.Deal != nil || encode(v.TradeParties) != "[0,2]" {
			t.Fatalf("unexpected public proposal for seat %d", seat)
		}
	}
	for _, seat := range []int{0, 2} {
		if v := project(g, seat); v.Deal == nil || v.Deal.Give.Cash != 450 {
			t.Fatalf("missing terms for participant %d", seat)
		}
	}
}
