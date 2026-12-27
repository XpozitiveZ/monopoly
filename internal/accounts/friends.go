package accounts

import (
	"database/sql"
	"errors"
	"net/http"

	"monopoly/internal/httpx"
)

func (a *API) friend(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	me, err := a.SessionID(r)
	if err != nil {
		internal(w, err)
		return
	}
	if me == 0 {
		fail(w, 401, "unauthorized", "Войдите в аккаунт.")
		return
	}
	var other int64
	err = a.db.QueryRowContext(ctx, "SELECT id FROM accounts WHERE nick_key=$1", normalize(r.PathValue("nick"))).Scan(&other)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "not_found", "Игрок не найден.")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if me == other {
		fail(w, 400, "self", "Нельзя добавить себя.")
		return
	}
	// Serialize changes in either direction before testing for a reverse row.
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT id FROM accounts WHERE id=$1 FOR NO KEY UPDATE", min(me, other)); err != nil {
		internal(w, err)
		return
	}
	direction := r.URL.Query().Get("request")
	switch {
	case direction == "incoming" && r.Method == http.MethodPost:
		// Accept only a request that still exists, never send a new one instead.
		_, err = tx.ExecContext(ctx, `
			INSERT INTO friend_requests(sender,recipient)
			SELECT recipient,sender FROM friend_requests
			WHERE sender=$2 AND recipient=$1
			ON CONFLICT DO NOTHING`, me, other)
	case r.Method == http.MethodDelete && (direction == "incoming" || direction == "outgoing"):
		sender, recipient := me, other
		if direction == "incoming" {
			sender, recipient = other, me
		}
		// A stale cancel button must not remove an accepted friendship.
		_, err = tx.ExecContext(ctx, `
			DELETE FROM friend_requests WHERE sender=$1 AND recipient=$2
			AND NOT EXISTS (SELECT 1 FROM friend_requests WHERE sender=$2 AND recipient=$1)`, sender, recipient)
	case direction != "":
		fail(w, 400, "request", "Некорректный тип заявки.")
		return
	case r.Method == http.MethodDelete:
		_, err = tx.ExecContext(ctx, "DELETE FROM friend_requests WHERE (sender,recipient) IN (($1,$2),($2,$1))", me, other)
	default:
		_, err = tx.ExecContext(ctx, "INSERT INTO friend_requests(sender,recipient) VALUES ($1,$2) ON CONFLICT DO NOTHING", me, other)
	}
	if err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type member struct {
	ID     int64   `json:"id"`
	Nick   string  `json:"nick"`
	Avatar *string `json:"avatar"`
}

func (a *API) writeProfile(w http.ResponseWriter, r *http.Request, u user) {
	me, err := a.SessionID(r)
	if err != nil {
		internal(w, err)
		return
	}
	rows, err := a.db.QueryContext(r.Context(), `SELECT a.id,a.nick,a.avatar,
 EXISTS(SELECT 1 FROM friend_requests WHERE sender=$1 AND recipient=a.id),
 EXISTS(SELECT 1 FROM friend_requests WHERE sender=a.id AND recipient=$1)
 FROM account_cards a WHERE a.id IN (
 SELECT recipient FROM friend_requests WHERE sender=$1
 UNION SELECT sender FROM friend_requests WHERE recipient=$1)
 ORDER BY a.nick_key`, u.ID)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	friends, incoming, outgoing := []member{}, []member{}, []member{}
	relation := "none"
	for rows.Next() {
		var p member
		var sent, received bool
		if err = rows.Scan(&p.ID, &p.Nick, &p.Avatar, &sent, &received); err != nil {
			internal(w, err)
			return
		}
		if sent && received {
			friends = append(friends, p)
		} else if me == u.ID && received {
			incoming = append(incoming, p)
		} else if me == u.ID && sent {
			outgoing = append(outgoing, p)
		}
		if p.ID == me {
			switch {
			case sent && received:
				relation = "friends"
			case sent:
				relation = "incoming"
			default:
				relation = "outgoing"
			}
		}
	}
	if err = rows.Err(); err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, 200, struct {
		user
		Friends  []member `json:"friends"`
		Incoming []member `json:"incoming"`
		Outgoing []member `json:"outgoing"`
		Relation string   `json:"relation"`
	}{u, friends, incoming, outgoing, relation})
}
