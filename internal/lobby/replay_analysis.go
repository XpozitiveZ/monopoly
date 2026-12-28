package lobby

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"monopoly/internal/analysis"
	"monopoly/internal/game"
	"monopoly/internal/httpx"
)

const replayRuns = 1024
const cacheVersion = analysis.Version + "-rules1-1024"

type frameEvaluation struct {
	Review      *analysis.Review   `json:"review,omitempty"`
	Version     int64              `json:"version"`
	Forecast    *analysis.Forecast `json:"forecast,omitempty"`
	Unavailable bool               `json:"unavailable,omitempty"`
}

// Authorize before both scheduling work and serving cached results. The caller
// never submits a board, algorithm, seed or simulation budget.
func (a *API) replayAnalysis(w http.ResponseWriter, r *http.Request, uid int64) error {
	ctx, id := r.Context(), r.PathValue("room")
	var req struct{ Focus, After int64 }
	if !decode(w, r, &req) || req.Focus < 0 || req.After < 0 {
		return bad
	}
	var allowed bool
	err := a.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM rooms r WHERE r.id=$1 AND r.status='finished'
 AND EXISTS(SELECT FROM replay_frames WHERE room_id=r.id AND version=1)
 AND (NOT (r.settings->>'private')::boolean OR EXISTS(SELECT FROM match_results WHERE room_id=r.id AND user_id=$2)))`, id, uid).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return problem{404, "Повтор недоступен."}
	}
	_, err = a.db.ExecContext(ctx, `INSERT INTO replay_analysis(room_id,version,algorithm)
 SELECT room_id,version,$2 FROM replay_frames WHERE room_id=$1 AND NOT EXISTS
 (SELECT 1 FROM replay_analysis WHERE room_id=$1 AND algorithm=$2)
 ON CONFLICT DO NOTHING`, id, cacheVersion)
	if err != nil {
		return err
	}
	if req.Focus > 0 {
		_, err = a.db.ExecContext(ctx, `UPDATE replay_analysis SET available_at=now()-interval '1 day'
 WHERE room_id=$1 AND algorithm=$2 AND version=$3 AND result IS NULL AND available_at<=now()`, id, cacheVersion, req.Focus)
		if err != nil {
			return err
		}
	}
	rows, err := a.db.QueryContext(ctx, `SELECT coalesce(result_id,0),CASE WHEN result_id>$3 THEN result END FROM replay_analysis WHERE room_id=$1 AND algorithm=$2 ORDER BY version`, id, cacheVersion, req.After)
	if err != nil {
		return err
	}
	defer rows.Close()
	cursor := req.After
	results := []json.RawMessage{}
	total, ready := 0, 0
	for rows.Next() {
		var seq int64
		var raw []byte
		if err = rows.Scan(&seq, &raw); err != nil {
			return err
		}
		total++
		if seq > 0 {
			ready++
			cursor = max(cursor, seq)
		}
		if raw != nil {
			results = append(results, raw)
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	httpx.JSON(w, 200, map[string]any{"ready": ready, "total": total, "frames": results, "cursor": cursor})
	return nil
}

// Reconstruct the recorded position from the immutable initial board and
// current lots only. In particular no future action or dice are consulted.
func restoreFrame(first, raw []byte) (*game.State, time.Time, error) {
	var board struct{ Fields []game.Field }
	var frame replayFrame
	if err := json.Unmarshal(first, &board); err != nil {
		return nil, time.Time{}, err
	}
	if err := json.Unmarshal(raw, &frame); err != nil {
		return nil, time.Time{}, err
	}
	if len(board.Fields) != 40 {
		return nil, time.Time{}, errors.New("missing initial board")
	}
	g := &frame.State
	g.Fields = board.Fields
	for i := range g.Fields {
		f := &g.Fields[i]
		f.Owner = nil
		f.Level = 0
		f.Mortgaged = false
		f.MortgageRound = 0
		f.MortgageTurns = 0
		f.Label = f.Price
		f.Unit = ""
	}
	for _, lot := range frame.Lots {
		if lot.Index < 0 || lot.Index >= 40 {
			return nil, time.Time{}, errors.New("invalid replay lot")
		}
		f := &g.Fields[lot.Index]
		f.Owner = &lot.Owner
		f.Level = lot.Level
		f.Mortgaged = lot.Mortgaged
		f.MortgageTurns = lot.Turns
		f.MortgageRound = lot.Round
		f.Label = lot.Label
		f.Unit = lot.Unit
	}
	g.Messages = nil
	if g.Phase == "buy" && g.PurchasePrice == 0 {
		return nil, time.Time{}, errors.New("incompatible purchase rules")
	}
	return g, frame.ServerTime, nil
}

func (a *API) runReplayAnalysis(ctx context.Context) {
	for ctx.Err() == nil {
		delay := time.Second
		if !a.liveOdds.busy() {
			err := a.computeFrame(ctx)
			if err == nil {
				delay = 50 * time.Millisecond
			} else if !errors.Is(err, sql.ErrNoRows) && ctx.Err() == nil {
				log.Printf("replay analysis: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

// Lease one frame. A crash only delays it, and no transaction is held during simulation.
func (a *API) computeFrame(ctx context.Context) error {
	var id string
	var version int64
	var first, raw, prior, decision []byte
	err := a.db.QueryRowContext(ctx, `WITH job AS (
 SELECT room_id,version,algorithm FROM replay_analysis WHERE algorithm=$1 AND result IS NULL AND available_at<=now()
 ORDER BY available_at,version LIMIT 1 FOR UPDATE SKIP LOCKED
 ), claimed AS (
 UPDATE replay_analysis a SET available_at=now()+interval '60 seconds'
 FROM job j WHERE (a.room_id,a.version,a.algorithm)=(j.room_id,j.version,j.algorithm)
 RETURNING a.room_id,a.version)
 SELECT c.room_id,c.version,b.frame,f.frame,f.decision,
 (SELECT p.frame FROM replay_frames p WHERE p.room_id=c.room_id AND p.version<c.version ORDER BY p.version DESC LIMIT 1)
 FROM claimed c
 JOIN replay_frames b ON b.room_id=c.room_id AND b.version=1
 JOIN replay_frames f ON f.room_id=c.room_id AND f.version=c.version`, cacheVersion).Scan(&id, &version, &first, &raw, &decision, &prior)
	if err != nil {
		return err
	}
	result := frameEvaluation{Version: version, Unavailable: true}
	g, at, err := restoreFrame(first, raw)
	if err == nil {
		work, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		var f analysis.Forecast
		f, err = (analysis.Config{Runs: replayRuns, Seed: 42}).Evaluate(work, g, at)
		if err == nil && f.Completed >= replayRuns*9/10 {
			result.Forecast = &f
			result.Unavailable = false
			if len(prior) > 0 {
				before, _, e := restoreFrame(first, prior)
				var action game.Action
				if e == nil && len(decision) > 0 && json.Unmarshal(decision, &action) == nil {
					result.Review = analysis.ReviewMove(work, before, at, action)
				} else if e == nil && before.Automatic() && (before.Phase == "dice" || before.Phase == "wheelResult") {
					result.Review = &analysis.Review{Mark: "dice"}
				}
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		log.Printf("unavailable replay frame %d: %v", version, err)
	}
	_, err = a.db.ExecContext(ctx, `UPDATE replay_analysis SET result=$4,result_id=nextval('replay_result_seq') WHERE room_id=$1 AND version=$2 AND algorithm=$3 AND result IS NULL`, id, version, cacheVersion, encode(result))
	if err != nil {
		return fmt.Errorf("save analysis: %w", err)
	}
	return nil
}
