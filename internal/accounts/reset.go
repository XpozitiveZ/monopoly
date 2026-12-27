package accounts

import (
	"crypto/rand"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/smtp"
	"time"

	"monopoly/internal/httpx"
)

// SMTP uses STARTTLS, and never falls back to plaintext delivery.
func SMTP(addr, from, username, password, origin string) func(string, string) error {
	return func(email, token string) error {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			return err
		}
		conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
		if err != nil {
			return err
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(8 * time.Second))
		c, err := smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
		defer c.Close()
		if err = c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
		if username != "" {
			if err = c.Auth(smtp.PlainAuth("", username, password, host)); err != nil {
				return err
			}
		}
		if err = c.Mail(from); err != nil {
			return err
		}
		if err = c.Rcpt(email); err != nil {
			return err
		}
		body, err := c.Data()
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(body, "From: %s\r\nTo: %s\r\nSubject: Monopoly - password reset\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nСсылка для смены пароля действует 30 минут:\r\n%s/restore#token=%s\r\n", from, email, origin, token)
		if err != nil {
			return err
		}
		return body.Close()
	}
}

func (a *API) restore(w http.ResponseWriter, r *http.Request) {
	var req struct{ Email string }
	if !decode(w, r, &req) {
		return
	}
	email := normalize(req.Email)
	if !validEmail(email) {
		fail(w, 400, "email", "Некорректная электронная почта.")
		return
	}
	if a.send == nil {
		fail(w, 503, "mail_unavailable", "Отправка писем пока не настроена.")
		return
	}
	token := rand.Text()
	result, err := a.db.ExecContext(r.Context(), `INSERT INTO password_resets(user_id,digest,expires_at)
 SELECT id,$1,now()+interval '30 minutes' FROM accounts WHERE email=$2
 ON CONFLICT(user_id) DO UPDATE SET digest=EXCLUDED.digest,expires_at=EXCLUDED.expires_at
 WHERE password_resets.expires_at < now()+interval '29 minutes'`, digest(token), email)
	if err != nil {
		internal(w, err)
		return
	}
	if n, _ := result.RowsAffected(); n == 1 {
		go func() {
			if err := a.send(email, token); err != nil {
				log.Printf("password reset delivery failed: %T", err)
			}
		}()
	}
	// Identical response for an unknown address and a queued request.
	httpx.JSON(w, 200, map[string]bool{"sent": true})
}

func (a *API) reset(w http.ResponseWriter, r *http.Request) {
	var req struct{ Token, Password, PasswordRetype string }
	if !decode(w, r, &req) {
		return
	}
	if req.Token == "" || !validPassword(req.Password, req.PasswordRetype) {
		fail(w, 400, "invalid_reset", "Проверьте ссылку и пароли (4–32 символа).")
		return
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		internal(w, err)
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, "DELETE FROM password_resets WHERE digest=$1 AND expires_at>now() RETURNING user_id", digest(req.Token)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 400, "invalid_token", "Ссылка недействительна или устарела.")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if _, err = tx.ExecContext(ctx, "UPDATE accounts SET password_hash=$1 WHERE id=$2", hash, id); err != nil {
		internal(w, err)
		return
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM account_sessions WHERE user_id=$1", id); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	a.cookie(w, "")
	w.WriteHeader(204)
}
