package lobby

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/http"
	"os"
	"strings"
	"time"

	"monopoly/internal/analysis"
	"monopoly/internal/game"
	"monopoly/internal/httpx"
)

const localModel = "local/go"

type botModel struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Provider  string `json:"provider"`
	Available bool   `json:"available"`
}

func (a *API) botModels(w http.ResponseWriter, r *http.Request, uid int64) error {
	httpx.JSON(w, 200, a.catalog())
	return nil
}
func (a *API) catalog() []botModel {
	models := []botModel{{localModel, "Локальный бот", "local", true}}
	names := map[string]string{
		"openai/gpt-6-luna":                 "GPT-6 Luna",
		"deepseek/deepseek-v4.1-flash":      "DeepSeek V4.1 Flash",
		"deepseek/deepseek-v4.1-flash-1214": "DeepSeek V4.1 Flash 1214",
		"google/gemini-3.8-flash":           "Gemini 3.8 Flash",
		"anthropic/claude-sonnet-5.5-kiro":  "Claude Sonnet 5.5",
	}
	seen := map[string]bool{localModel: true}
	for _, raw := range strings.Split(os.Getenv("APIMIRA_MODEL_IDS"), ",") {
		id := strings.TrimSpace(raw)
		provider, name, ok := strings.Cut(id, "/")
		if !ok || name == "" || provider == "" || seen[id] {
			continue
		}
		seen[id] = true
		if names[id] != "" {
			name = names[id]
		}
		models = append(models, botModel{id, name, provider, a.ai != nil && a.ai.Key != ""})
	}
	return models
}

func (a *API) enabled(id string) bool {
	for _, m := range a.catalog() {
		if m.ID == id {
			return m.Available
		}
	}
	return false
}

func (a *API) editBot(w http.ResponseWriter, r *http.Request, tx *sql.Tx, room Room) error {
	ctx := r.Context()
	if id := r.PathValue("bot"); id != "" {
		res, err := tx.ExecContext(ctx, "DELETE FROM seats WHERE room_id=$1 AND bot_id=$2", room.ID, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return conflict
		}
		return nil
	}
	var req struct {
		ModelID  string
		Seat     *int
		Revision int64
	}
	if !decode(w, r, &req) || req.Seat == nil || *req.Seat < 0 || *req.Seat >= room.Settings.Players {
		return bad
	}
	if !a.enabled(req.ModelID) {
		return problem{400, "Эта модель пока недоступна."}
	}
	if room.Revision != req.Revision {
		return conflict
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO seats(room_id,seat,bot_id,bot_model) VALUES($1,$2,$3,$4)", room.ID, *req.Seat, rand.Text(), req.ModelID)
	return err
}

// Called under the room row lock. Move from left to right, so a destination
// is always vacant. The visual vs separator has no corresponding DB seat.
func compactSeats(ctx context.Context, tx *sql.Tx, room Room) error {
	rows, err := tx.QueryContext(ctx, "SELECT seat FROM seats WHERE room_id=$1 ORDER BY seat", room.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var seats []int
	for rows.Next() {
		var k int
		if err = rows.Scan(&k); err != nil {
			return err
		}
		seats = append(seats, k)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	next := 0
	for _, k := range seats {
		if room.Settings.Teams && k >= 2 {
			next = max(next, 2)
		}
		if k != next {
			if _, err = tx.ExecContext(ctx, "UPDATE seats SET seat=$3 WHERE room_id=$1 AND seat=$2", room.ID, k, next); err != nil {
				return err
			}
		}
		next++
	}
	return nil
}

func botTurn(g *game.State) bool {
	return g.Phase != "finished" && !g.Automatic() && g.Players[g.Actor()].BotModel != ""
}

// The clock holds a row lock; local selection is bounded and does no I/O.
// Applying, recording the frame and scheduling the next actor commit together.
func playBot(ctx context.Context, tx *sql.Tx, g *game.State, now time.Time) error {
	i := g.Actor()
	action := analysis.LocalAction(g, now)
	if err := g.Apply(i, action, now); err != nil {
		return err
	}
	if action.Type == "propose" {
		g.Players[i].LastOfferRound = g.Round
	}
	return saveDecision(ctx, tx, g, i, action)
}
