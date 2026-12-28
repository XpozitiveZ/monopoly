package lobby

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"monopoly/internal/game"
	"monopoly/internal/httpx"
)

// Keep immutable company details only once. Each frame lists all currently
// owned lots, so a seek needs the initial board but no intermediate frames.
type replayLot struct {
	Index     int    `json:"index"`
	Owner     int    `json:"owner"`
	Level     int    `json:"level"`
	Mortgaged bool   `json:"mortgaged"`
	Turns     int    `json:"mortgageTurns"`
	Round     int    `json:"mortgageRound"`
	Label     int    `json:"labelValue"`
	Unit      string `json:"labelUnit"`
}
type replayFrame struct {
	view
	Actor  *int        `json:"actor,omitempty"`
	Action string      `json:"action,omitempty"`
	Lots   []replayLot `json:"lots"`
}

// Keep only parameters actually consumed by Apply. Client-supplied extras
// must not influence alternative selection or persist arbitrary payloads.
func recordedDecision(a game.Action) game.Action {
	d := game.Action{Type: a.Type}
	switch a.Type {
	case "build", "sell", "mortgage", "redeem", "jump":
		d.Index = a.Index
	case "propose":
		d.To, d.Give, d.Receive = a.To, a.Give, a.Receive
	case "accept", "decline", "cancelTrade":
		d.TradeID = a.TradeID
	case "spin":
		d.Bullets = a.Bullets
	case "jackpot":
		d.Faces = a.Faces
	}
	return d
}

func capture(ctx context.Context, tx *sql.Tx, g *game.State, actor *int, action string, at time.Time) error {
	public := *g
	public.Messages = nil
	for _, m := range g.Messages {
		if m.Version != g.Version {
			continue
		}
		if m.Chat {
			return nil
		}
		public.Messages = append(public.Messages, m)
	}
	f := replayFrame{view: project(&public, -1), Actor: actor, Action: action, Lots: []replayLot{}}
	// Only the finished-game endpoint serves these frames. Restore the terms
	// here, never in the live spectator projection.
	f.ServerTime = at
	f.Elapsed = int(at.Sub(g.Started).Seconds())
	f.Deal = g.Deal
	f.TradeParties = nil
	for i, lot := range f.Fields {
		if lot.Owner != nil {
			f.Lots = append(f.Lots, replayLot{i, *lot.Owner, lot.Level, lot.Mortgaged, lot.MortgageTurns, lot.MortgageRound, lot.Label, lot.Unit})
		}
	}
	if g.Version != 1 {
		f.Fields = nil
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO replay_frames(room_id,version,frame) VALUES($1,$2,$3)", g.Room, g.Version, encode(f))
	return err
}

func (a *API) replay(w http.ResponseWriter, r *http.Request, uid int64) error {
	rows, err := a.db.QueryContext(r.Context(), `SELECT f.frame FROM replay_frames f JOIN rooms r ON r.id=f.room_id
 WHERE f.room_id=$1 AND r.status='finished'
 AND EXISTS(SELECT FROM replay_frames WHERE room_id=r.id AND version=1)
 AND (NOT (r.settings->>'private')::boolean OR EXISTS(SELECT FROM match_results WHERE room_id=r.id AND user_id=$2))
 ORDER BY f.version`, r.PathValue("room"), uid)
	if err != nil {
		return err
	}
	defer rows.Close()
	frames := []json.RawMessage{}
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return err
		}
		frames = append(frames, data)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(frames) == 0 {
		return problem{404, "Повтор недоступен."}
	}
	httpx.JSON(w, 200, frames)
	return nil
}
