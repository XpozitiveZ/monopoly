package lobby

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"monopoly/internal/botai"
	"monopoly/internal/game"
	"monopoly/internal/httpx"
)

func (a *API) touch(ctx context.Context, id string, uid int64) (map[int64]bool, error) {
	if uid != 0 {
		_, err := a.db.ExecContext(ctx, `INSERT INTO presence VALUES($1,$2,now())
 ON CONFLICT(room_id,user_id) DO UPDATE SET seen_at=now()`, id, uid)
		if err != nil {
			return nil, err
		}
	}
	rows, err := a.db.QueryContext(ctx, "SELECT user_id FROM presence WHERE room_id=$1 AND seen_at>now()-interval '12 seconds'", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[int64]bool{}
	for rows.Next() {
		var u int64
		if err = rows.Scan(&u); err != nil {
			return nil, err
		}
		seen[u] = true
	}
	return seen, rows.Err()
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readGame(ctx context.Context, q queryer, id string, lock bool) (*game.State, error) {
	stmt := "SELECT state FROM games WHERE room_id=$1"
	if lock {
		stmt += " FOR UPDATE"
	}
	var data []byte
	if err := q.QueryRowContext(ctx, stmt, id).Scan(&data); err != nil {
		return nil, err
	}
	g := new(game.State)
	return g, json.Unmarshal(data, g)
}

type fieldOptions struct {
	Index   int      `json:"fieldIndex"`
	Actions []string `json:"actions"`
}
type view struct {
	TradeParties []int    `json:"tradeParties"`
	AccountID    int64    `json:"accountId"`
	Viewers      []string `json:"viewers"`
	game.State
	Self         int            `json:"self"`
	ServerTime   time.Time      `json:"serverTime"`
	Elapsed      int            `json:"elapsed"`
	Allowed      []string       `json:"allowedActions"`
	Options      []fieldOptions `json:"fieldActions"`
	MortgageTerm int            `json:"mortgageTerm"`
	AuctionStep  int            `json:"auctionStep"`
}

// Always project private data into a fresh client-specific snapshot.
func project(g *game.State, i int) view {
	now := time.Now().UTC()
	v := view{
		State: *g, Self: i, ServerTime: now, Elapsed: int(now.Sub(g.Started).Seconds()),
		Allowed: g.Allowed(i), Options: []fieldOptions{},
		MortgageTerm: g.MortgageLimit(), AuctionStep: game.AuctionStep,
	}
	if i >= 0 {
		v.AccountID = g.Players[i].ID
	}
	if d := g.Deal; d != nil && i != d.From && i != d.To {
		v.TradeParties = []int{d.From, d.To}
		v.Deal = nil
	}
	if g.Ended != nil {
		v.Elapsed = int(g.Ended.Sub(g.Started).Seconds())
	}
	v.Messages = []game.Message{}
	for _, m := range g.Messages {
		if m.Channel == "all" || i >= 0 && m.Player != nil && (*m.Player == i ||
			m.Channel == "private" && m.Recipient != nil && *m.Recipient == i ||
			m.Channel == "team" && g.Players[*m.Player].Team == g.Players[i].Team) {
			v.Messages = append(v.Messages, m)
		}
	}
	v.Fields = append([]game.Field(nil), g.Fields...)
	for k, f := range v.Fields {
		if f.Price == 0 {
			continue
		}
		v.Fields[k].Label = g.Rate(f)
		v.Fields[k].Unit = "k"
		if f.Owner != nil && len(f.Multipliers) > 0 {
			v.Fields[k].Unit = "x"
		}
		if opts := g.Options(i, f); len(opts) > 0 {
			v.Options = append(v.Options, fieldOptions{k, opts})
		}
	}
	return v
}

// A private room ID is an invitation, never a seat.
func canWatch(r *http.Request, g *game.State) bool {
	return g.Phase != "finished" && r.URL.Query().Get("watch") == "1"
}
func (a *API) viewers(ctx context.Context, g *game.State) ([]string, error) {
	rows, err := a.db.QueryContext(ctx, "SELECT a.id,a.nick FROM presence p JOIN accounts a ON p.user_id=a.id WHERE room_id=$1 AND seen_at>now()-interval '12 seconds' ORDER BY a.nick_key", g.Room)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var id int64
		var nick string
		if err = rows.Scan(&id, &nick); err != nil {
			return nil, err
		}
		if g.Seat(id) < 0 {
			names = append(names, nick)
		}
	}
	return names, rows.Err()
}
func (a *API) snapshot(w http.ResponseWriter, r *http.Request, uid int64) error {
	g, err := readGame(r.Context(), a.db, r.PathValue("room"), false)
	if err != nil {
		return err
	}
	i := g.Seat(uid)
	if i < 0 && !canWatch(r, g) {
		return denied
	}
	v := project(g, i)
	v.AccountID = uid
	v.Viewers, err = a.viewers(r.Context(), g)
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, v)
	return nil
}
func save(ctx context.Context, tx *sql.Tx, g *game.State, actor *int, action string) error {
	g.Version++
	g.UpdatePeaks()
	if err := record(ctx, tx, g, actor, action, time.Now().UTC()); err != nil {
		return err
	}
	var check *time.Time
	if g.Phase == "finished" {
		if _, err := tx.ExecContext(ctx, "DELETE FROM bot_quotes WHERE room_id=$1", g.Room); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM bot_memory WHERE room_id=$1", g.Room); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE rooms SET status='finished' WHERE id=$1", g.Room); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM seats WHERE room_id=$1", g.Room); err != nil {
			return err
		}
	} else {
		for _, p := range g.Players {
			if p.Status != "active" && p.BotModel == "" {
				if _, err := tx.ExecContext(ctx, "DELETE FROM seats WHERE room_id=$1 AND user_id=$2", g.Room, p.ID); err != nil {
					return err
				}
			}
		}
		next := time.Now().Add(2 * time.Second)
		if botTurn(g) {
			next = time.Now().Add(900 * time.Millisecond)
		}
		if due := g.NextDeadline(); due != nil && due.Before(next) {
			next = *due
		}
		check = &next
	}
	_, err := tx.ExecContext(ctx, "UPDATE games SET state=$2,version=$3,next_check=CASE WHEN $5 AND bot_ticket IS NOT NULL THEN next_check WHEN $5 THEN least(next_check,$4::timestamptz) ELSE $4 END, bot_ticket=CASE WHEN $5 THEN bot_ticket END WHERE room_id=$1", g.Room, encode(g), g.Version, check, action == "")
	if err == nil {
		_, err = tx.ExecContext(ctx, "SELECT pg_notify('table_changed',$1)", g.Room)
	}
	return err
}

var uuid = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

type command struct {
	ID      string      `json:"commandId"`
	Version int64       `json:"expectedVersion"`
	Action  game.Action `json:"action"`
}
type chatInput struct {
	Channel, Text string
	Recipient     *int
}

func (a *API) command(w http.ResponseWriter, r *http.Request, uid int64) error {
	ctx, id := r.Context(), r.PathValue("room")
	chat := strings.HasSuffix(r.URL.Path, "/messages")
	var c command
	var m chatInput
	if chat {
		if !decode(w, r, &m) {
			return bad
		}
	} else if !decode(w, r, &c) || !uuid.MatchString(c.ID) {
		return bad
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	g, err := readGame(ctx, tx, id, true)
	if err != nil {
		return err
	}
	i := g.Seat(uid)
	if i < 0 && (!chat || !canWatch(r, g) || m.Channel != "all") {
		return denied
	}
	now := time.Now().UTC()
	if g.Expire(now) {
		if err = save(ctx, tx, g, nil, "automatic"); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		return conflict
	}
	if chat {
		m.Text = strings.TrimSpace(m.Text)
		if m.Text == "" || utf8.RuneCountInString(m.Text) > 200 {
			return bad
		}
		switch m.Channel {
		case "all":
		case "team":
			if !g.Teams || !g.Active(i) {
				return denied
			}
		case "private":
			if g.Teams || !g.Active(i) || m.Recipient == nil || !g.Active(*m.Recipient) {
				return denied
			}
			var blocked bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM account_blocks WHERE (owner_id,blocked_id) IN (($1,$2),($2,$1)))`, uid, g.Players[*m.Recipient].ID).Scan(&blocked); err != nil {
				return err
			}
			if blocked {
				return denied
			}
		default:
			return bad
		}
		msg := game.Message{Chat: true, Channel: m.Channel, Player: &i, Text: m.Text}
		if m.Channel == "private" {
			msg.Recipient = m.Recipient
		}
		if i < 0 {
			msg.Player = nil
			if err = tx.QueryRowContext(ctx, "SELECT nick FROM accounts WHERE id=$1", uid).Scan(&msg.Name); err != nil {
				return err
			}
		} else if !g.Active(i) {
			msg.Player = nil
			msg.Name = g.Players[i].Name
		}
		g.Append(msg)
	} else {
		res, err := tx.ExecContext(ctx, "INSERT INTO game_receipts VALUES($1,$2,$3) ON CONFLICT DO NOTHING", id, uid, c.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			tx.Rollback()
			httpx.JSON(w, 200, project(g, i))
			return nil
		}
		if g.Version != c.Version {
			return conflict
		}
		if err = g.Apply(i, c.Action, now); err != nil {
			return problem{409, err.Error()}
		}
	}
	if chat {
		err = save(ctx, tx, g, &i, "")
	} else {
		err = saveDecision(ctx, tx, g, i, c.Action)
	}
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if chat {
		msg := g.Messages[len(g.Messages)-1]
		if target := botai.Recipient(g, msg); target >= 0 && g.Phase != "finished" {
			select {
			case a.chatJobs <- chatJob{id, target, botai.Line{From: i, To: target, Channel: msg.Channel, Text: msg.Text}}:
			default:
			}
		}
		httpx.JSON(w, 201, msg)
	} else {
		httpx.JSON(w, 200, project(g, i))
	}
	return nil
}

// Human and bot commands use the same history and replay pipeline.
func saveDecision(ctx context.Context, tx *sql.Tx, g *game.State, i int, action game.Action) error {
	if err := save(ctx, tx, g, &i, action.Type); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE replay_frames SET decision=$3 WHERE room_id=$1 AND version=$2", g.Room, g.Version, encode(recordedDecision(action)))
	return err
}

// SSE sends the latest committed version, not a backlog of stale actions.
func (a *API) stream(w http.ResponseWriter, r *http.Request, uid int64) error {
	ctx, id := r.Context(), r.PathValue("room")
	g, err := readGame(ctx, a.db, id, false)
	if err != nil {
		return err
	}
	i := g.Seat(uid)
	if i < 0 && !canWatch(r, g) {
		return denied
	}
	flush := http.NewResponseController(w)
	var odds *liveJob
	var ready <-chan struct{}
	if i < 0 {
		unwatch := a.liveOdds.watch(id)
		defer unwatch()
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	updates, unsubscribe := a.sub.subscribe(id)
	defer unsubscribe()
	// Recheck the version on heartbeat as a fallback after listener reconnects.
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	var version int64
	ping := true
	var viewers []string
	for {
		now := time.Now()
		if ping {
			u, err := a.session(r)
			if err != nil || u != uid {
				return nil
			}
			if _, err = a.touch(ctx, id, uid); err != nil {
				return nil
			}
			viewers, err = a.viewers(ctx, g)
			if err != nil {
				return nil
			}
		}
		var latest int64
		if err = a.db.QueryRowContext(ctx, "SELECT version FROM games WHERE room_id=$1", id).Scan(&latest); err != nil {
			return nil
		}
		if latest != version || ping {
			flush.SetWriteDeadline(now.Add(10 * time.Second))
			if latest != version {
				if g.Version != latest {
					g, err = readGame(ctx, a.db, id, false)
					if err != nil {
						return nil
					}
				}
				version = g.Version
				v := project(g, i)
				v.AccountID = uid
				v.Viewers = viewers
				_, err = fmt.Fprintf(w, "id: %d\nevent: state\ndata: %s\n\n", version, encode(v))
				if i < 0 {
					ready = nil
					if g.Phase != "trade" && g.Phase != "dice" && g.Phase != "moving" {
						odds = a.liveOdds.submit(g, now)
						if odds != nil {
							ready = odds.done
						}
					}
				}
			} else {
				_, err = fmt.Fprintf(w, "event: heartbeat\ndata: %s\n\n", encode(map[string]any{"viewers": viewers}))
			}
			if err != nil || flush.Flush() != nil {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			ping = true
		case <-updates:
			ping = false
		case <-ready:
			ready = nil
			ping = false
			if odds.result != nil {
				flush.SetWriteDeadline(time.Now().Add(10 * time.Second))
				_, err = fmt.Fprintf(w, "event: analysis\ndata: %s\n\n", encode(map[string]any{"version": version, "forecast": odds.result}))
				if err != nil || flush.Flush() != nil {
					return nil
				}
			}
		}
	}
}

// Deadlines survive restarts. Multiple workers can safely claim distinct rows.
func (a *API) Run(ctx context.Context) {
	for range 2 {
		go a.chatWorker(ctx)
	}
	go a.liveOdds.run(ctx)
	go a.runReplayAnalysis(ctx)
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		for n := 0; n < 100; n++ {
			err := a.check(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				log.Printf("table clock: %v", err)
				break
			}
		}
	}
}
func (a *API) check(ctx context.Context) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw []byte
	var ticket string
	err = tx.QueryRowContext(ctx, `SELECT state,coalesce(bot_ticket,'') FROM games WHERE next_check<=now()
 ORDER BY next_check LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&raw, &ticket)
	if err != nil {
		return err
	}
	var g game.State
	if err = json.Unmarshal(raw, &g); err != nil {
		return err
	}
	now := time.Now().UTC()
	expired := g.Expire(now)
	changed := expired
	if now.Sub(g.Started) >= 12*time.Second && g.Phase != "finished" {
		rows, e := tx.QueryContext(ctx, "SELECT user_id FROM presence WHERE room_id=$1 AND seen_at>now()-interval '12 seconds'", g.Room)
		if e != nil {
			return e
		}
		online := map[int64]bool{}
		for rows.Next() {
			var id int64
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			online[id] = true
		}
		if e = rows.Err(); e != nil {
			return e
		}
		for i, p := range g.Players {
			if p.BotModel != "" {
				continue
			}
			if online[p.ID] != p.Connected {
				g.Connect(i, online[p.ID], now)
				changed = true
			}
		}
	}
	if !expired && botTurn(&g) {
		if ticket == "" && !changed && g.Players[g.Actor()].BotModel != localModel {
			if started, e := a.beginDecision(ctx, tx, &g, now); started || e != nil {
				return e
			}
		}
		err = playBot(ctx, tx, &g, now)
	} else if changed {
		err = save(ctx, tx, &g, nil, "automatic")
	} else {
		_, err = tx.ExecContext(ctx, "UPDATE games SET next_check=least(now()+interval '2 seconds',$2::timestamptz) WHERE room_id=$1", g.Room, g.NextDeadline())
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
