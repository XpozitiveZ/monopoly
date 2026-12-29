package lobby

import (
	"context"
	"crypto/rand"
	"database/sql"
	"math"
	"net/http"
	"time"

	"github.com/lib/pq"

	"monopoly/internal/game"
	"monopoly/internal/httpx"
)

// Randomly match four distinct active accounts. The queue lock serializes the short
// pairing step across API replicas. No game processing holds this lock.
func (a *API) queue(w http.ResponseWriter, r *http.Request, uid int64) error {
	ctx := r.Context()
	if r.Method == "PUT" {
		if _, err := a.db.ExecContext(ctx, "UPDATE matchmaking SET seen_at=now() WHERE user_id=$1 AND seen_at>now()-interval '20 seconds'", uid); err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	}
	if r.Method == "DELETE" {
		if _, err := a.db.ExecContext(ctx, "DELETE FROM matchmaking WHERE user_id=$1", uid); err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	}
	if r.Method == "GET" {
		var count int
		var waiting bool
		err := a.db.QueryRowContext(ctx, `SELECT count(*),coalesce(bool_or(user_id=$1),false) FROM matchmaking WHERE seen_at>now()-interval '20 seconds'`, uid).Scan(&count, &waiting)
		if err != nil {
			return err
		}
		httpx.JSON(w, 200, map[string]any{"count": count, "waiting": waiting})
		return nil
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "LOCK TABLE matchmaking IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM matchmaking WHERE seen_at<=now()-interval '20 seconds' OR user_id IN (SELECT user_id FROM seats)`); err != nil {
		return err
	}
	var occupied bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM seats WHERE user_id=$1)", uid).Scan(&occupied); err != nil {
		return err
	}
	if occupied {
		return conflict
	}
	ids := []int64{uid}
	for len(ids) < 4 {
		var next int64
		err = tx.QueryRowContext(ctx, `SELECT user_id FROM matchmaking m
 WHERE NOT (user_id=ANY($1::bigint[])) AND NOT EXISTS(
 SELECT FROM account_blocks b WHERE (b.owner_id=m.user_id AND b.blocked_id=ANY($1))
 OR (b.blocked_id=m.user_id AND b.owner_id=ANY($1)))
 ORDER BY random() LIMIT 1`, pq.Array(ids)).Scan(&next)
		if err == sql.ErrNoRows {
			break
		}
		if err != nil {
			return err
		}
		ids = append(ids, next)
	}
	if len(ids) < 4 {
		if _, err = tx.ExecContext(ctx, "INSERT INTO matchmaking(user_id) VALUES($1) ON CONFLICT(user_id) DO UPDATE SET seen_at=now()", uid); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		httpx.JSON(w, 200, map[string]any{"waiting": true})
		return nil
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM matchmaking WHERE user_id=ANY($1)", pq.Array(ids)); err != nil {
		return err
	}
	id := rand.Text()
	settings := Settings{Players: 4, Timers: true, TurnSeconds: game.DefaultTurnSeconds, ModeID: "competitive"}
	if _, err = tx.ExecContext(ctx, "INSERT INTO rooms(id,owner_id,settings,status) VALUES($1,$2,$3,'started')", id, uid, encode(settings)); err != nil {
		return err
	}
	people := make([]game.Player, settings.Players)
	rows, err := tx.QueryContext(ctx, "SELECT id,nick,avatar FROM account_cards WHERE id=ANY($1) ORDER BY random()", pq.Array(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		p := &people[n]
		if err = rows.Scan(&p.ID, &p.Name, &p.Avatar); err != nil {
			return err
		}
		n++
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if n != settings.Players {
		return conflict
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO seats(room_id,seat,user_id) VALUES($1,0,$2),($1,1,$3),($1,2,$4),($1,3,$5)", id, people[0].ID, people[1].ID, people[2].ID, people[3].ID); err != nil {
		return err
	}
	g := game.New(id, people, false, true, 0, settings.TurnSeconds, time.Now().UTC())
	g.Configure("competitive", modes["competitive"].title, 0)
	if _, err = tx.ExecContext(ctx, "INSERT INTO games VALUES($1,$2,1,now()+interval '12 seconds')", id, encode(g)); err != nil {
		return err
	}
	if err = capture(ctx, tx, g, nil, "start", g.Started); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	httpx.JSON(w, 200, map[string]any{"waiting": false, "roomId": id})
	return nil
}

// Called only when inserting a ranked match's first immutable results.
func rate(ctx context.Context, tx *sql.Tx, g *game.State) error {
	var winner int64
	for _, p := range g.Players {
		if g.Won(p.Team) {
			winner = p.ID
		}
	}
	// Lock accounts in a stable order: eliminated players may already be in another match.
	rows, err := tx.QueryContext(ctx, `SELECT a.id,a.rating FROM accounts a JOIN match_results m ON m.user_id=a.id WHERE m.room_id=$1 ORDER BY a.id FOR UPDATE OF a`, g.Room)
	if err != nil {
		return err
	}
	defer rows.Close()
	ratings := map[int64]int{}
	for rows.Next() {
		var id int64
		var rating int
		if err := rows.Scan(&id, &rating); err != nil {
			return err
		}
		ratings[id] = rating
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if _, ok := ratings[winner]; !ok || len(ratings) != len(g.Players) {
		return conflict
	}
	// Split the Elo K factor across opponents; transfer at least one point per loss.
	deltas := map[int64]int{}
	for id, rating := range ratings {
		if id == winner {
			continue
		}
		loss := max(1, int(math.Round(32/float64(len(ratings)-1)/(1+math.Pow(10, float64(ratings[winner]-rating)/400)))))
		for _, p := range g.Players {
			if p.ID == id && (p.Status == "timeout" || p.Status == "surrendered") {
				loss += 5
			}
		}
		loss = min(loss, rating)
		deltas[id] = -loss
		deltas[winner] += loss
	}
	deltas[winner] = min(deltas[winner], 5000-ratings[winner])
	for id, delta := range deltas {
		if _, err := tx.ExecContext(ctx, `WITH scored AS (UPDATE match_results SET rating_delta=$1 WHERE room_id=$2 AND user_id=$3 RETURNING user_id)
 UPDATE accounts SET rating=rating+$1 FROM scored WHERE id=scored.user_id`, delta, g.Room, id); err != nil {
			return err
		}
	}
	return nil
}
