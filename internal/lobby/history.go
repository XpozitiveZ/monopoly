package lobby

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"monopoly/internal/game"
	"monopoly/internal/httpx"
)

func record(ctx context.Context, tx *sql.Tx, g *game.State, actor *int, action string, at time.Time) error {
	if err := capture(ctx, tx, g, actor, action, at); err != nil {
		return err
	}
	for _, m := range g.Messages {
		if m.Chat || m.Version != g.Version {
			continue
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO game_events(room_id,message_id,version,body) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING", g.Room, m.ID, g.Version, encode(m)); err != nil {
			return err
		}
	}
	if g.Ended == nil || g.Winner == nil {
		return nil
	}
	var inserted int64
	for _, p := range g.Players {
		if p.BotModel != "" {
			continue
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO match_results(room_id,user_id,finished_at,won,capital,score)
  VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, g.Room, p.ID, g.Ended, g.Won(p.Team), p.PeakCapital, p.Score)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		inserted += n
	}
	if g.ModeID == "competitive" && inserted == int64(len(g.Players)) {
		return rate(ctx, tx, g)
	}
	return nil
}

type summary struct {
	Replay  bool       `json:"hasReplay"`
	ModeID  string     `json:"modeId"`
	Delta   int        `json:"ratingDelta"`
	Title   string     `json:"title"`
	ID      string     `json:"roomId"`
	Players []string   `json:"players"`
	Teams   bool       `json:"teams"`
	Started time.Time  `json:"started"`
	Round   int        `json:"round"`
	Viewers int        `json:"viewers"`
	Ended   *time.Time `json:"ended,omitempty"`
	Won     bool       `json:"won"`
	Capital int        `json:"peakCapital"`
	Score   int        `json:"score"`
}

const summaryColumns = `g.room_id, coalesce(g.state->>'modeId','regular'), coalesce(g.state->>'title','Обычная игра'), (g.state->>'started')::timestamptz, (g.state->>'round')::int,
 (g.state->>'teams')::boolean, (SELECT jsonb_agg(p->>'name' ORDER BY n) FROM jsonb_array_elements(g.state->'players') WITH ORDINALITY t(p,n))`

func (a *API) live(w http.ResponseWriter, r *http.Request, uid int64) error {
	rows, err := a.db.QueryContext(r.Context(), `SELECT `+summaryColumns+`,
 (SELECT count(*) FROM presence v WHERE v.room_id=g.room_id AND v.seen_at>now()-interval '12 seconds'
 AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(g.state->'players') p WHERE (p->>'userId')::bigint=v.user_id))
 FROM games g JOIN rooms r ON r.id=g.room_id
 WHERE r.status='started' AND (NOT (r.settings->>'private')::boolean
 OR EXISTS(SELECT 1 FROM friends WHERE user_id=$1 AND friend_id=r.owner_id)
 OR EXISTS(SELECT 1 FROM jsonb_array_elements(g.state->'players') p WHERE (p->>'userId')::bigint=$1))
 ORDER BY r.created_at DESC LIMIT 100`, uid)
	if err != nil {
		return err
	}
	defer rows.Close()
	return summaries(w, rows, true)
}
func (a *API) history(w http.ResponseWriter, r *http.Request, uid int64) error {
	rows, err := a.db.QueryContext(r.Context(), `WITH matches AS (
 SELECT x.room_id,x.finished_at,x.won,x.capital,x.score,x.rating_delta
 FROM match_results x JOIN accounts a ON a.id=x.user_id WHERE a.nick_key=$1
 UNION ALL
 SELECT g.room_id,NULL,false,0,0,0 FROM games g JOIN rooms r ON r.id=g.room_id
 JOIN accounts a ON a.nick_key=$1 WHERE r.status='started'
 AND EXISTS(SELECT FROM jsonb_array_elements(g.state->'players') p WHERE (p->>'userId')::bigint=a.id)
 )
 SELECT `+summaryColumns+`,x.finished_at,x.won,x.capital,x.score,x.rating_delta,
 x.finished_at IS NOT NULL AND EXISTS(SELECT FROM replay_frames WHERE room_id=r.id AND version=1)
 FROM matches x JOIN games g USING(room_id) JOIN rooms r ON r.id=x.room_id
 WHERE NOT (r.settings->>'private')::boolean
 OR EXISTS(SELECT FROM jsonb_array_elements(g.state->'players') p WHERE (p->>'userId')::bigint=$2)
 OR (r.status='started' AND EXISTS(SELECT FROM friends WHERE user_id=$2 AND friend_id=r.owner_id))
 ORDER BY x.finished_at DESC NULLS FIRST,r.created_at DESC LIMIT 50`, strings.ToLower(r.PathValue("nick")), uid)
	if err != nil {
		return err
	}
	defer rows.Close()
	return summaries(w, rows, false)
}
func summaries(w http.ResponseWriter, rows *sql.Rows, live bool) error {
	list := []summary{}
	for rows.Next() {
		var s summary
		var players []byte
		dest := []any{&s.ID, &s.ModeID, &s.Title, &s.Started, &s.Round, &s.Teams, &players}
		if live {
			dest = append(dest, &s.Viewers)
		} else {
			dest = append(dest, &s.Ended, &s.Won, &s.Capital, &s.Score, &s.Delta, &s.Replay)
		}
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		if err := json.Unmarshal(players, &s.Players); err != nil {
			return err
		}
		list = append(list, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.JSON(w, 200, list)
	return nil
}
func (a *API) journal(w http.ResponseWriter, r *http.Request, uid int64) error {
	rows, err := a.db.QueryContext(r.Context(), `SELECT e.body || jsonb_build_object('round',f.frame->'round','elapsed',f.frame->'elapsed') FROM game_events e JOIN rooms r ON r.id=e.room_id JOIN replay_frames f ON f.room_id=e.room_id AND f.version=e.version
 WHERE e.room_id=$1 AND r.status='finished' AND (NOT (r.settings->>'private')::boolean
 OR EXISTS(SELECT 1 FROM match_results x WHERE x.room_id=r.id AND x.user_id=$2)) ORDER BY e.id`, r.PathValue("room"), uid)
	if err != nil {
		return err
	}
	defer rows.Close()
	events := []json.RawMessage{}
	for rows.Next() {
		var data []byte
		if err = rows.Scan(&data); err != nil {
			return err
		}
		events = append(events, data)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	httpx.JSON(w, 200, events)
	return nil
}
func (a *API) leaderboard(w http.ResponseWriter, r *http.Request, uid int64) error {
	query := `SELECT a.nick,a.rating,count(*) FILTER (WHERE won) AS wins,count(*) AS matches
 FROM match_results x JOIN accounts a ON a.id=x.user_id JOIN rooms r ON r.id=x.room_id
 WHERE NOT (r.settings->>'private')::boolean AND `
	if r.URL.Query().Get("by") != "" {
		return bad
	}
	query += `r.settings->>'modeId'='competitive' AND (r.settings->>'players')::int=4
 AND finished_at>=date_trunc('week',now(),'Europe/Moscow')
 GROUP BY a.id ORDER BY a.rating DESC,wins DESC,a.nick_key LIMIT 10`
	rows, err := a.db.QueryContext(r.Context(), query)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var nick string
		var rating, wins, matches int
		if err = rows.Scan(&nick, &rating, &wins, &matches); err != nil {
			return err
		}
		list = append(list, map[string]any{"nick": nick, "rating": rating, "wins": wins, "matches": matches})
	}
	if err = rows.Err(); err != nil {
		return err
	}
	httpx.JSON(w, 200, list)
	return nil
}
