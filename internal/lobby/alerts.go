package lobby

import (
	"net/http"

	"monopoly/internal/httpx"
)

// Derive pending items from their source: a cancelled request or a finished
// game disappears without maintaining a second read/unread state.
func (a *API) alerts(w http.ResponseWriter, r *http.Request, uid int64) error {
	rows, err := a.db.QueryContext(r.Context(), `
WITH pending AS (
 SELECT sender, count(*) AS unread, max(id) AS latest
 FROM direct_messages WHERE recipient=$1 AND read_at IS NULL GROUP BY sender
), items AS (
 SELECT 'game' AS kind, '' AS nick, room_id AS room, '' AS body, 1 AS amount, 0 AS priority, 0 AS seq
 FROM seats JOIN rooms ON rooms.id=room_id WHERE user_id=$1 AND status='started'
 UNION ALL
 SELECT 'friend', a.nick, '', '', 1, 1, 0
 FROM friend_requests f JOIN accounts a ON a.id=f.sender
 WHERE f.recipient=$1 AND NOT EXISTS(SELECT FROM friends WHERE user_id=$1 AND friend_id=f.sender)
 AND NOT EXISTS(SELECT FROM account_blocks WHERE owner_id=$1 AND blocked_id=f.sender)
 UNION ALL
 SELECT 'message', a.nick, '', m.body, p.unread, 2, p.latest
 FROM pending p JOIN accounts a ON a.id=p.sender JOIN direct_messages m ON m.id=p.latest
 WHERE NOT EXISTS(SELECT FROM account_blocks WHERE owner_id=$1 AND blocked_id=p.sender)
)
SELECT kind,nick,room,body,amount FROM items ORDER BY priority,seq DESC,nick`, uid)
	if err != nil {
		return err
	}
	defer rows.Close()
	type alert struct {
		Kind  string `json:"kind"`
		Nick  string `json:"nick,omitempty"`
		Room  string `json:"roomId,omitempty"`
		Text  string `json:"text,omitempty"`
		Count int    `json:"count"`
	}
	items := []alert{}
	for rows.Next() {
		var item alert
		if err := rows.Scan(&item.Kind, &item.Nick, &item.Room, &item.Text, &item.Count); err != nil {
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "private, no-store")
	httpx.JSON(w, 200, items)
	return nil
}
