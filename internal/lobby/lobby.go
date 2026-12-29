package lobby

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
	"monopoly/internal/botai"
	"monopoly/internal/game"
	"monopoly/internal/httpx"
)

//go:embed schema.sql
var schema string

type API struct {
	ai       *botai.Client
	aiSlots  chan struct{}
	chatJobs chan chatJob
	liveOdds *liveQueue
	sub      subscriptions
	db       *sql.DB
	session  func(*http.Request) (int64, error)
}
type Settings struct {
	ModeID      string `json:"modeId,omitempty"`
	Minutes     int    `json:"minutes,omitempty"`
	Private     bool   `json:"private"`
	Autostart   bool   `json:"autostart"`
	Players     int    `json:"players"`
	Teams       bool   `json:"teams"`
	Timers      bool   `json:"timers"`
	TurnSeconds int    `json:"turnSeconds"`
	Corner      int    `json:"corner"`
}

func (s Settings) validate() error {
	if _, ok := modes[s.ModeID]; !ok || s.ModeID == "competitive" {
		return bad
	}
	if s.ModeID == "retro" && (s.Teams || s.Corner != 0) {
		return bad
	}
	if s.ModeID == "disposition" && s.Players != 3 {
		return problem{400, "В «Раскладе» участвуют три игрока."}
	}
	if s.ModeID == "timed" {
		switch s.Minutes {
		case 15, 30, 45, 60, 90, 120, 150, 180:
		default:
			return problem{400, "Выберите продолжительность партии."}
		}
	} else if s.Minutes != 0 {
		return bad
	}
	switch s.TurnSeconds {
	case 15, 30, 45, 60, 75, 90:
	default:
		return problem{400, "Выберите время хода: 15, 30, 45, 60, 75 или 90 секунд."}
	}
	if s.Players < 2 || s.Players > 5 || (s.Teams && s.Players != 4) {
		return problem{400, "Нужно от двух до пяти игроков, для 2×2 — ровно четыре."}
	}
	if s.Corner < 0 || s.Corner > 3 {
		return problem{400, "Неизвестное угловое поле."}
	}
	return nil
}

type Member struct {
	BotID    string  `json:"botId,omitempty"`
	BotModel string  `json:"botModel,omitempty"`
	Avatar   *string `json:"avatar,omitempty"`
	ID       int64   `json:"id,omitempty"`
	Nick     string  `json:"nick,omitempty"`
	Online   bool    `json:"online,omitempty"`
	Slot     string  `json:"slot,omitempty"`
}
type Room struct {
	Revision int64    `json:"revision"`
	Code     string   `json:"code,omitempty"`
	ModeID   string   `json:"modeId"`
	ID       string   `json:"id"`
	Owner    int64    `json:"ownerId"`
	Status   string   `json:"status"`
	Settings Settings `json:"settings"`
	Players  []Member `json:"players"`
	Title    string   `json:"title"`
	Submode  int      `json:"submode"`
	Flags    []string `json:"flags"`
}

var modes = map[string]struct {
	title   string
	submode int
}{
	"retro": {"Ретро", 4}, "regular": {"Обычная игра", 0}, "competitive": {"Соревновательный", 1},
	"speeddie": {"Быстрая игра", 2}, "rearrange-v3": {"Перестановка", 2},
	"disposition": {"Расклад", 5}, "timed": {"На время", 6},
}

type endpoint func(http.ResponseWriter, *http.Request, int64) error
type problem struct {
	status  int
	message string
}

func (p problem) Error() string { return p.message }

var bad = problem{400, "Проверьте параметры запроса."}
var denied = problem{403, "Действие недоступно."}
var conflict = problem{409, "Состояние изменилось. Обновите данные."}

func New(ctx context.Context, db *sql.DB, session func(*http.Request) (int64, error)) (*API, error) {
	_, err := db.ExecContext(ctx, schema)
	if err == nil {
		err = fillMissingCodes(ctx, db)
	}
	return &API{db: db, session: session, liveOdds: newLiveQueue(), ai: botai.New(os.Getenv("APIMIRA_API_KEY")), aiSlots: make(chan struct{}, 4), chatJobs: make(chan chatJob, 24)}, err
}
func (a *API) Routes(m *http.ServeMux) {
	for pattern, fn := range map[string]endpoint{
		"GET /api/v1/bots/models":                a.botModels,
		"POST /api/v1/rooms/{room}/bots":         a.change,
		"DELETE /api/v1/rooms/{room}/bots/{bot}": a.change,
		"PUT /api/v1/matchmaking":                a.queue,
		"POST /api/v1/matchmaking":               a.queue,
		"DELETE /api/v1/matchmaking":             a.queue,
		"GET /api/v1/matchmaking":                a.queue,
		"GET /api/v1/tables":                     a.live,
		"GET /api/v1/history/{nick}":             a.history,
		"GET /api/v1/tables/{room}/history":      a.journal,
		"GET /api/v1/tables/{room}/replay":       a.replay,
		"POST /api/v1/tables/{room}/analysis":    a.replayAnalysis,
		"GET /api/v1/leaderboard":                a.leaderboard,
		"GET /api/v1/notifications":              a.alerts,
		"GET /api/v1/rooms":                      a.rooms, "POST /api/v1/rooms": a.create,
		"GET /api/v1/rooms/recent-start":  a.recentStart,
		"POST /api/v1/rooms/join-by-code": a.joinByCode,
		"GET /api/v1/rooms/{room}":        a.room,
		"POST /api/v1/rooms/{room}/join":  a.change, "POST /api/v1/rooms/{room}/leave": a.change,
		"POST /api/v1/rooms/{room}/start": a.change, "PUT /api/v1/rooms/{room}": a.change,
		"DELETE /api/v1/rooms/{room}": a.change,
		"GET /api/v1/lobby/messages":  a.chat, "POST /api/v1/lobby/messages": a.chat,
		"GET /api/v1/tables/{room}": a.snapshot, "GET /api/v1/tables/{room}/events": a.stream,
		"POST /api/v1/tables/{room}/commands": a.command, "POST /api/v1/tables/{room}/messages": a.command,
	} {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			uid, err := a.session(r)
			if err == nil && uid == 0 && pattern != "GET /api/v1/rooms" && pattern != "GET /api/v1/lobby/messages" && pattern != "GET /api/v1/leaderboard" {
				err = problem{401, "Войдите в аккаунт."}
			}
			if err == nil {
				err = fn(w, r, uid)
			}
			if err != nil {
				var p problem
				var pg *pq.Error
				switch {
				case errors.As(err, &p):
				case errors.Is(err, sql.ErrNoRows):
					p = problem{404, "Комната не найдена."}
				case errors.As(err, &pg) && pg.Code == "23505":
					p = problem{409, "Место занято или вы уже в комнате."}
				default:
					log.Printf("lobby: %v", err)
					p = problem{500, "Ошибка сервера."}
				}
				httpx.JSON(w, p.status, map[string]string{"code": http.StatusText(p.status), "message": p.message})
			}
		})
	}
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}
func encode(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

const selectRooms = `SELECT r.id,r.owner_id,r.status,r.settings,r.revision,coalesce((SELECT code FROM room_codes WHERE room_id=r.id),''),
 (SELECT coalesce(jsonb_object_agg(s.seat,jsonb_build_object('id',s.user_id,'nick',a.nick,'avatar',a.avatar,'botId',s.bot_id,'botModel',s.bot_model,'online',
 EXISTS(SELECT 1 FROM presence p WHERE p.user_id=s.user_id AND p.room_id IN ('',r.id) AND p.seen_at>now()-interval '12 seconds'))),'{}')
 FROM seats s LEFT JOIN account_cards a ON s.user_id=a.id WHERE s.room_id=r.id) FROM rooms r `

type scanner interface{ Scan(...any) error }

func readRoom(row scanner) (Room, error) {
	var room Room
	var settings, players []byte
	if err := row.Scan(&room.ID, &room.Owner, &room.Status, &settings, &room.Revision, &room.Code, &players); err != nil {
		return room, err
	}
	room.Settings.TurnSeconds = game.DefaultTurnSeconds
	if err := json.Unmarshal(settings, &room.Settings); err != nil {
		return room, err
	}
	seats := map[int]Member{}
	if err := json.Unmarshal(players, &seats); err != nil {
		return room, err
	}
	if room.Settings.ModeID == "" {
		room.Settings.ModeID = "regular"
	}
	room.ModeID = room.Settings.ModeID
	room.Title = modes[room.ModeID].title
	room.Submode = modes[room.ModeID].submode
	if room.ModeID == "timed" {
		room.Title += fmt.Sprintf(" · %d мин", room.Settings.Minutes)
	}
	room.Flags = []string{[]string{"park", "roulette", "jackpot", "wormhole"}[room.Settings.Corner]}
	if !room.Settings.Timers {
		room.Flags = append(room.Flags, "notimers")
	}
	for i := 0; i < room.Settings.Players; i++ {
		if i == 2 && room.Settings.Teams {
			room.Players = append(room.Players, Member{Slot: "vs"})
		}
		p, ok := seats[i]
		if p.BotID != "" {
			p.Nick = fmt.Sprintf("Бот %d", i+1)
		}
		if !ok {
			p.Slot = "join"
		}
		room.Players = append(room.Players, p)
	}
	return room, nil
}
func (a *API) rooms(w http.ResponseWriter, r *http.Request, uid int64) error {
	rows, err := a.db.QueryContext(r.Context(), selectRooms+`WHERE (status='waiting' AND
 (NOT (settings->>'private')::boolean OR EXISTS(SELECT 1 FROM friends WHERE user_id=$1 AND friend_id=r.owner_id)))
 OR EXISTS(SELECT 1 FROM seats WHERE room_id=r.id AND user_id=$1) ORDER BY created_at DESC`, uid)
	if err != nil {
		return err
	}
	defer rows.Close()
	rooms := []Room{}
	for rows.Next() {
		room, err := readRoom(rows)
		if err != nil {
			return err
		}
		room.hideCodeFromGuests(uid)
		rooms = append(rooms, room)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	httpx.JSON(w, 200, map[string]any{"rooms": rooms})
	return nil
}

// A seat identifies the participant. Once their table stream has connected,
// visiting another screen must not send them back, even from a second tab.
func (a *API) recentStart(w http.ResponseWriter, r *http.Request, uid int64) error {
	var id string
	var remaining int64
	err := a.db.QueryRowContext(r.Context(), `
		SELECT s.room_id, floor(extract(epoch FROM
			((g.state->>'started')::timestamptz + interval '15 seconds' - now())) * 1000)::bigint
		FROM seats s JOIN games g ON g.room_id=s.room_id
		WHERE s.user_id=$1 AND NOT EXISTS (
			SELECT 1 FROM presence p WHERE p.room_id=s.room_id AND p.user_id=s.user_id
		)`, uid).Scan(&id, &remaining)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && remaining <= 0) {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"roomId": id, "remainingMs": remaining})
	return nil
}

func (a *API) room(w http.ResponseWriter, r *http.Request, uid int64) error {
	room, err := readRoom(a.db.QueryRowContext(r.Context(), selectRooms+"WHERE id=$1", r.PathValue("room")))
	if err != nil {
		return err
	}
	room.hideCodeFromGuests(uid)
	httpx.JSON(w, 200, room)
	return nil
}
func (a *API) create(w http.ResponseWriter, r *http.Request, uid int64) error {
	var req struct {
		Settings struct {
			Settings
			Seconds *int `json:"turnSeconds"`
		}
		Mode, Submode int
		Title, ModeID string
	}
	if !decode(w, r, &req) || req.Mode != 0 {
		return bad
	}
	if req.ModeID == "" {
		req.ModeID = "regular"
	}
	if req.Submode != modes[req.ModeID].submode {
		return bad
	}
	settings := req.Settings.Settings
	settings.ModeID = req.ModeID
	settings.TurnSeconds = game.DefaultTurnSeconds
	if req.Settings.Seconds != nil {
		settings.TurnSeconds = *req.Settings.Seconds
	} else if req.ModeID == "regular" {
		settings.TurnSeconds = 90
	}
	if req.ModeID == "rearrange-v3" && settings.Teams {
		return problem{400, "Перестановка доступна только для одиночных игроков."}
	}
	if err := settings.validate(); err != nil {
		return err
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id := rand.Text()
	if _, err = tx.ExecContext(ctx, "DELETE FROM matchmaking WHERE user_id=$1", uid); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO rooms(id,owner_id,settings) VALUES($1,$2,$3)", id, uid, encode(settings)); err != nil {
		return err
	}
	if err = assignCode(ctx, tx, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO seats(room_id,seat,user_id) VALUES($1,0,$2)", id, uid); err != nil {
		return err
	}
	room, err := readRoom(tx.QueryRowContext(ctx, selectRooms+"WHERE id=$1", id))
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	httpx.JSON(w, 201, room)
	return nil
}
func (a *API) change(w http.ResponseWriter, r *http.Request, uid int64) error {
	return a.changeRoom(w, r, uid, "")
}
func (a *API) changeRoom(w http.ResponseWriter, r *http.Request, uid int64, code string) error {
	ctx, id := r.Context(), r.PathValue("room")
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner int64
	var status string
	if code != "" {
		err = tx.QueryRowContext(ctx, "SELECT room_id FROM room_codes WHERE code=$1", code).Scan(&id)
		if err == sql.ErrNoRows {
			return problem{404, "Игра с таким кодом не найдена."}
		}
		if err != nil {
			return err
		}
	}
	if err = tx.QueryRowContext(ctx, "SELECT owner_id,status FROM rooms WHERE id=$1 FOR UPDATE", id).Scan(&owner, &status); err != nil {
		return err
	}
	if status != "waiting" {
		return conflict
	}
	room, err := readRoom(tx.QueryRowContext(ctx, selectRooms+"WHERE id=$1", id))
	if err != nil {
		return err
	}
	start := strings.HasSuffix(r.URL.Path, "/start")
	botEdit := r.PathValue("bot") != "" || strings.HasSuffix(r.URL.Path, "/bots")
	switch {
	case botEdit:
		if owner != uid || room.ModeID == "competitive" {
			return denied
		}
		err = a.editBot(w, r, tx, room)
	case code != "" || strings.HasSuffix(r.URL.Path, "/join"):
		var req struct{ Seat *int }
		if code != "" {
			seat := 0
			for _, p := range room.Players {
				if p.Slot == "vs" {
					continue
				}
				if p.Slot == "join" {
					req.Seat = &seat
					break
				}
				seat++
			}
			if req.Seat == nil {
				return problem{409, "В этой игре нет свободных мест."}
			}
		} else if !decode(w, r, &req) || req.Seat == nil || *req.Seat < 0 || *req.Seat >= room.Settings.Players {
			return bad
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM matchmaking WHERE user_id=$1", uid); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO seats(room_id,seat,user_id) VALUES($1,$2,$3)", id, *req.Seat, uid)
	case strings.HasSuffix(r.URL.Path, "/leave"):
		if owner == uid {
			return denied
		}
		res, e := tx.ExecContext(ctx, "DELETE FROM seats WHERE room_id=$1 AND user_id=$2", id, uid)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return denied
		}
	case owner != uid:
		return denied
	case r.Method == "DELETE":
		_, err = tx.ExecContext(ctx, "DELETE FROM rooms WHERE id=$1", id)
	default:
		s := room.Settings
		if !decode(w, r, &s) || s.Teams != room.Settings.Teams || s.ModeID != room.ModeID {
			return bad
		}
		if err := s.validate(); err != nil {
			return err
		}
		for i, p := range room.Players {
			if !s.Teams && i >= s.Players && (p.ID != 0 || p.BotID != "") {
				return conflict
			}
		}
		_, err = tx.ExecContext(ctx, "UPDATE rooms SET settings=$2 WHERE id=$1", id, encode(s))
	}
	if err != nil {
		return err
	}
	if r.Method != "DELETE" || botEdit {
		if err = compactSeats(ctx, tx, room); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE rooms SET revision=revision+1 WHERE id=$1", id); err != nil {
			return err
		}
	}
	if (r.Method == "DELETE" && !botEdit) || strings.HasSuffix(r.URL.Path, "/leave") {
		if err = tx.Commit(); err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	}
	room, err = readRoom(tx.QueryRowContext(ctx, selectRooms+"WHERE id=$1", id))
	if err != nil {
		return err
	}
	var people []game.Player
	for _, p := range room.Players {
		if p.BotID != "" {
			people = append(people, game.Player{ID: -int64(len(people) + 1), Name: p.Nick, BotModel: p.BotModel})
		} else if p.ID != 0 {
			people = append(people, game.Player{ID: p.ID, Name: p.Nick, Avatar: p.Avatar})
		}
	}
	if start || room.Settings.Autostart && len(people) == room.Settings.Players {
		if len(people) != room.Settings.Players {
			return problem{409, "Дождитесь заполнения всех мест или уменьшите число игроков."}
		}
		g := game.New(id, people, room.Settings.Teams, room.Settings.Timers, room.Settings.Corner, room.Settings.TurnSeconds, time.Now().UTC())
		g.Configure(room.ModeID, room.Title, room.Settings.Minutes)
		if _, err = tx.ExecContext(ctx, "INSERT INTO games VALUES($1,$2,1,now()+interval '12 seconds')", id, encode(g)); err != nil {
			return err
		}
		if err = capture(ctx, tx, g, nil, "start", g.Started); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE rooms SET status='started' WHERE id=$1", id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM room_codes WHERE room_id=$1", id); err != nil {
			return err
		}
		room.Code = ""
		room.Status = "started"
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	httpx.JSON(w, 200, room)
	return nil
}

type message struct {
	ID   string `json:"id"`
	Nick string `json:"nick"`
	Time string `json:"time"`
	Text string `json:"text"`
}

func (a *API) chat(w http.ResponseWriter, r *http.Request, uid int64) error {
	ctx := r.Context()
	if r.Method == "POST" {
		var req struct{ Text string }
		if !decode(w, r, &req) {
			return bad
		}
		body := strings.TrimSpace(req.Text)
		if body == "" || utf8.RuneCountInString(body) > 500 {
			return bad
		}
		var m message
		err := a.db.QueryRowContext(ctx, `INSERT INTO lobby_messages(user_id,body) VALUES($1,$2)
 RETURNING id,(SELECT nick FROM accounts WHERE id=$1),to_char(sent_at AT TIME ZONE 'Europe/Moscow','HH24:MI'),body`, uid, body).Scan(&m.ID, &m.Nick, &m.Time, &m.Text)
		if err != nil {
			return err
		}
		httpx.JSON(w, 201, m)
		return nil
	}
	online, err := a.touch(ctx, "", uid)
	if err != nil {
		return err
	}
	rows, err := a.db.QueryContext(ctx, `SELECT m.id,a.nick,to_char(m.sent_at AT TIME ZONE 'Europe/Moscow','HH24:MI'),m.body FROM
 (SELECT * FROM lobby_messages m WHERE NOT EXISTS(SELECT 1 FROM account_blocks b WHERE b.owner_id=$1 AND b.blocked_id=m.user_id)
 ORDER BY id DESC LIMIT 100) m JOIN accounts a ON a.id=m.user_id ORDER BY m.id`, uid)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []message{}
	for rows.Next() {
		var m message
		if err = rows.Scan(&m.ID, &m.Nick, &m.Time, &m.Text); err != nil {
			return err
		}
		items = append(items, m)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	httpx.JSON(w, 200, map[string]any{"messages": items, "online": len(online)})
	return nil
}
