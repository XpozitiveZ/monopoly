package lobby

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"math/big"
	"net/http"
	"strings"
)

const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// The unique constraint arbitrates collisions even across API replicas.
func assignCode(ctx context.Context, tx *sql.Tx, id string) error {
	for range 16 {
		n, err := rand.Int(rand.Reader, big.NewInt(36*36*36*36))
		if err != nil {
			return err
		}
		v := n.Int64()
		var code [4]byte
		for i := range code {
			code[i] = alphabet[v%36]
			v /= 36
		}
		result, err := tx.ExecContext(ctx, "INSERT INTO room_codes(room_id,code) VALUES($1,$2) ON CONFLICT DO NOTHING", id, string(code[:]))
		if err != nil {
			return err
		}
		if count, _ := result.RowsAffected(); count == 1 {
			return nil
		}
	}
	return errors.New("room code allocation failed")
}

func fillMissingCodes(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for {
		var id string
		err = tx.QueryRowContext(ctx, `SELECT id FROM rooms WHERE status='waiting' AND NOT EXISTS
  (SELECT FROM room_codes WHERE room_id=rooms.id) LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id)
		if err == sql.ErrNoRows {
			return tx.Commit()
		}
		if err != nil {
			return err
		}
		if err = assignCode(ctx, tx, id); err != nil {
			return err
		}
	}
}

func (a *API) joinByCode(w http.ResponseWriter, r *http.Request, uid int64) error {
	var req struct{ Code string }
	if !decode(w, r, &req) {
		return bad
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if len(code) != 4 || strings.Trim(code, alphabet) != "" {
		return problem{400, "Введите четыре латинские буквы или цифры."}
	}
	// Keep the attempt even if the room lookup or seat transaction fails.
	var attempts int
	err := a.db.QueryRowContext(r.Context(), `INSERT INTO room_code_attempts AS a(user_id) VALUES($1)
 ON CONFLICT(user_id) DO UPDATE SET
 attempts=CASE WHEN a.since<=now()-interval '1 minute' THEN 1 ELSE a.attempts+1 END,
 since=CASE WHEN a.since<=now()-interval '1 minute' THEN now() ELSE a.since END RETURNING attempts`, uid).Scan(&attempts)
	if err != nil {
		return err
	}
	if attempts > 15 {
		return problem{429, "Слишком много попыток. Попробуйте через минуту."}
	}
	return a.changeRoom(w, r, uid, code)
}

func (room *Room) hideCodeFromGuests(uid int64) {
	for _, p := range room.Players {
		if uid != 0 && p.ID == uid {
			return
		}
	}
	room.Code = ""
}
