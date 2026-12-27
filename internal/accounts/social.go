package accounts

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"monopoly/internal/httpx"
)

type directMessage struct {
	ID   int64     `json:"id"`
	Text string    `json:"text"`
	At   time.Time `json:"sentAt"`
	Mine bool      `json:"mine"`
}
type conversation struct {
	Nick   string `json:"nick"`
	Text   string `json:"text"`
	Unread int    `json:"unread"`
}

func (a *API) social(w http.ResponseWriter, r *http.Request, uid int64) error {
	ctx := r.Context()
	nick := r.PathValue("nick")
	if nick == "" {
		if r.URL.Path == "/api/v1/blocks" {
			rows, err := a.db.QueryContext(ctx, "SELECT nick FROM account_blocks JOIN accounts ON blocked_id=id WHERE owner_id=$1 ORDER BY nick_key", uid)
			if err != nil {
				return err
			}
			defer rows.Close()
			names := []string{}
			for rows.Next() {
				var name string
				if err = rows.Scan(&name); err != nil {
					return err
				}
				names = append(names, name)
			}
			if err = rows.Err(); err != nil {
				return err
			}
			httpx.JSON(w, 200, names)
			return nil
		}
		return a.inbox(w, r, uid)
	}
	var peer int64
	if err := a.db.QueryRowContext(ctx, "SELECT id FROM accounts WHERE nick_key=$1", normalize(nick)).Scan(&peer); err != nil {
		return err
	}
	if uid == peer {
		message := "Выберите другого игрока."
		if strings.HasPrefix(r.URL.Path, "/api/v1/messages/") {
			message = "Нельзя отправить сообщение самому себе."
		}
		fail(w, 400, "self", message)
		return nil
	}
	if r.Method == "PUT" || r.Method == "DELETE" {
		stmt := "INSERT INTO account_blocks VALUES($1,$2) ON CONFLICT DO NOTHING"
		if r.Method == "DELETE" {
			stmt = "DELETE FROM account_blocks WHERE owner_id=$1 AND blocked_id=$2"
		}
		if _, err := a.db.ExecContext(ctx, stmt, uid, peer); err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	}
	if r.Method == "POST" {
		if strings.HasSuffix(r.URL.Path, "/read") {
			var req struct{ Through int64 }
			if !decode(w, r, &req) {
				return nil
			}
			if _, err := a.db.ExecContext(ctx, "UPDATE direct_messages SET read_at=now() WHERE sender=$1 AND recipient=$2 AND read_at IS NULL AND id<=$3", peer, uid, req.Through); err != nil {
				return err
			}
			w.WriteHeader(204)
			return nil
		}
		var req struct{ Text string }
		if !decode(w, r, &req) {
			return nil
		}
		text := strings.TrimSpace(req.Text)
		if text == "" || utf8.RuneCountInString(text) > 1000 {
			fail(w, 400, "text", "Сообщение должно содержать 1–1000 символов.")
			return nil
		}
		res, err := a.db.ExecContext(ctx, `INSERT INTO direct_messages(sender,recipient,body)
  SELECT $1::bigint,$2::bigint,$3 WHERE NOT EXISTS(
  SELECT 1 FROM account_blocks WHERE (owner_id,blocked_id) IN (($1,$2),($2,$1)))`, uid, peer, text)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			fail(w, 403, "blocked", "Переписка недоступна.")
			return nil
		}
		w.WriteHeader(204)
		return nil
	}
	rows, err := a.db.QueryContext(ctx, `SELECT id,body,sent_at,sender=$1 FROM
 (SELECT * FROM direct_messages WHERE (sender,recipient) IN (($1,$2),($2,$1)) ORDER BY id DESC LIMIT 100) m ORDER BY id`, uid, peer)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []directMessage{}
	for rows.Next() {
		var m directMessage
		if err = rows.Scan(&m.ID, &m.Text, &m.At, &m.Mine); err != nil {
			return err
		}
		list = append(list, m)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	httpx.JSON(w, 200, list)
	return nil
}

func (a *API) inbox(w http.ResponseWriter, r *http.Request, uid int64) error {
	rows, err := a.db.QueryContext(r.Context(), `WITH dm AS (
 SELECT id,body,recipient,read_at,CASE WHEN sender=$1 THEN recipient ELSE sender END AS peer
 FROM direct_messages WHERE sender=$1 OR recipient=$1
 ), latest AS (
 SELECT DISTINCT ON(peer) peer,id,body,count(*) FILTER(WHERE recipient=$1 AND read_at IS NULL) OVER (PARTITION BY peer) AS unread
 FROM dm ORDER BY peer,id DESC)
 SELECT nick,body,unread FROM latest l JOIN accounts a ON l.peer=a.id
 WHERE NOT EXISTS(SELECT 1 FROM account_blocks WHERE owner_id=$1 AND blocked_id=l.peer)
 ORDER BY l.id DESC`, uid)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []conversation{}
	for rows.Next() {
		var m conversation
		if err = rows.Scan(&m.Nick, &m.Text, &m.Unread); err != nil {
			return err
		}
		list = append(list, m)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	httpx.JSON(w, 200, list)
	return nil
}
