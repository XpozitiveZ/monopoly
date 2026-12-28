package accounts

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lib/pq"
	"golang.org/x/oauth2"
	"monopoly/internal/httpx"
)

// Do not retain abandoned imports until another user happens to sign in.
func (a *API) PurgeOAuth(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if _, err := a.db.ExecContext(ctx, `WITH expired AS (DELETE FROM oauth_flows WHERE expires_at<=now())
 DELETE FROM oauth_signups WHERE expires_at<=now()`); err != nil && ctx.Err() == nil {
			log.Printf("OAuth cleanup: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *API) transient(w http.ResponseWriter, name, value string) {
	age := 600
	if value == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/api/v1/auth/oauth/", MaxAge: age, Secure: a.secure, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}
func cookieHash(r *http.Request, name string) []byte {
	c, err := r.Cookie(name)
	if err != nil || c.Value == "" {
		return nil
	}
	return digest(c.Value)
}

func (a *API) startOAuth(w http.ResponseWriter, r *http.Request) {
	p := a.providers[r.PathValue("provider")]
	if p == nil {
		fail(w, 503, "unavailable", "Вход через этот сервис пока не настроен.")
		return
	}
	var input struct {
		Link    bool
		Imports selection
	}
	if !decode(w, r, &input) {
		return
	}
	ctx := r.Context()
	uid, err := a.SessionID(r)
	if err != nil {
		internal(w, err)
		return
	}
	var link any
	if input.Link {
		if uid == 0 {
			fail(w, 401, "session", "Войдите в аккаунт.")
			return
		}
		link = sessionDigest(r)
		input.Imports = selection{}
	} else if uid != 0 {
		fail(w, 409, "session", "Вы уже вошли. Используйте привязку в настройках.")
		return
	}
	state, browser, verifier := rand.Text(), rand.Text(), oauth2.GenerateVerifier()
	prefs, _ := json.Marshal(input.Imports)
	_, err = a.db.ExecContext(ctx, `WITH old_signups AS (DELETE FROM oauth_signups WHERE digest=$6)
 INSERT INTO oauth_flows(state,browser,provider,verifier,imports,link_session) VALUES($1,$2,$3,$4,$5,$7)`,
		digest(state), digest(browser), p.name, verifier, string(prefs), cookieHash(r, "signup"), link)
	if err != nil {
		internal(w, err)
		return
	}
	a.transient(w, "oauth", browser)
	a.transient(w, "signup", "")
	httpx.JSON(w, 200, map[string]string{"url": p.authorize(state, verifier, input.Imports)})
}

// State binds a single callback to its provider, the initiating browser and,
// for linking, the exact current session. Never send provider tokens to Vue.
func (a *API) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	p := a.providers[r.PathValue("provider")]
	q := r.URL.Query()
	redirect := func(path string) { http.Redirect(w, r, a.origin+path, http.StatusSeeOther) }
	if p == nil || q.Get("state") == "" {
		redirect("/auth/service?result=expired")
		return
	}
	var raw, link []byte
	var verifier string
	var prefs selection
	ctx := r.Context()
	err := a.db.QueryRowContext(ctx, `DELETE FROM oauth_flows WHERE state=$1 AND browser=$2 AND provider=$3 AND expires_at>now() RETURNING verifier,imports,link_session`, digest(q.Get("state")), cookieHash(r, "oauth"), p.name).Scan(&verifier, &raw, &link)
	if err != nil || json.Unmarshal(raw, &prefs) != nil {
		redirect("/auth/service?result=expired")
		return
	}
	a.transient(w, "oauth", "")
	result := func(code string) {
		if link != nil {
			redirect("/settings?oauth=" + code + "#social")
		} else {
			redirect("/auth/service?result=" + code)
		}
	}
	if q.Get("error") != "" || q.Get("code") == "" {
		result("cancelled")
		return
	}
	if link != nil && !bytes.Equal(link, sessionDigest(r)) {
		result("expired")
		return
	}
	exchangeCtx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	profile, err := p.exchange(exchangeCtx, q, verifier, prefs)
	if err != nil {
		log.Printf("OAuth %s exchange failed: %T", p.name, err)
		result("failed")
		return
	}
	if link != nil {
		res, err := a.db.ExecContext(ctx, `INSERT INTO account_identities(user_id,provider,subject)
  SELECT user_id,$2,$3 FROM account_sessions WHERE digest=$1 AND expires_at>now() ON CONFLICT DO NOTHING`, link, p.name, profile.Subject)
		if err != nil {
			log.Printf("OAuth %s link database error: %T", p.name, err)
			result("failed")
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			result("conflict")
			return
		}
		result("linked")
		return
	}
	if uid, err := a.SessionID(r); err != nil || uid != 0 {
		result("expired")
		return
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		result("failed")
		return
	}
	defer tx.Rollback()
	var uid int64
	err = tx.QueryRowContext(ctx, "SELECT user_id FROM account_identities WHERE provider=$1 AND subject=$2 FOR SHARE", p.name, profile.Subject).Scan(&uid)
	if err == nil {
		if a.createSession(w, r, tx, uid) {
			result("success")
		}
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		result("failed")
		return
	}
	tx.Rollback()
	if !validNick(profile.Nick) {
		profile.Nick = ""
	}
	avatar := p.importAvatar(ctx, profile)
	pending := rand.Text()
	_, err = a.db.ExecContext(ctx, `INSERT INTO oauth_signups(digest,provider,subject,nick,email,avatar) VALUES($1,$2,$3,$4,$5,$6)`, digest(pending), p.name, profile.Subject, profile.Nick, profile.Email, avatar)
	if err != nil {
		result("failed")
		return
	}
	a.transient(w, "signup", pending)
	result("signup")
}

func (a *API) signupPreview(w http.ResponseWriter, r *http.Request) {
	var nick, email, name string
	var avatar []byte
	err := a.db.QueryRowContext(r.Context(), "SELECT provider,nick,email,avatar FROM oauth_signups WHERE digest=$1 AND expires_at>now()", cookieHash(r, "signup")).Scan(&name, &nick, &email, &avatar)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 410, "expired", "Срок входа истёк. Войдите через сервис ещё раз.")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, 200, map[string]any{"provider": name, "nick": nick, "email": email, "avatar": avatar})
}

func (a *API) finishSignup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Nick                          string
		Accepted, UseEmail, UseAvatar bool
	}
	if !decode(w, r, &req) {
		return
	}
	req.Nick = strings.TrimSpace(req.Nick)
	if !validNick(req.Nick) {
		fail(w, 400, "nick", "Ник должен содержать от 2 до 20 символов без слешей.")
		return
	}
	if !req.Accepted {
		fail(w, 400, "rules", "Примите правила сайта.")
		return
	}
	if uid, err := a.SessionID(r); err != nil || uid != 0 {
		fail(w, 409, "session", "Проверьте текущий аккаунт.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var provider, subject string
	var avatar []byte
	u := user{Nick: req.Nick}
	err = tx.QueryRowContext(ctx, "DELETE FROM oauth_signups WHERE digest=$1 AND expires_at>now() RETURNING provider,subject,email,avatar", cookieHash(r, "signup")).Scan(&provider, &subject, &u.Email, &avatar)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 410, "expired", "Войдите через сервис ещё раз.")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if !req.UseEmail {
		u.Email = ""
	}
	err = tx.QueryRowContext(ctx, "INSERT INTO accounts(nick,nick_key,email) VALUES($1,$2,nullif($3,'')) RETURNING id", u.Nick, normalize(u.Nick), u.Email).Scan(&u.ID)
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Code == "23505" {
		if pg.Constraint == "accounts_email_key" {
			fail(w, 409, "email", "Почта уже занята. Войдите в существующий аккаунт и привяжите сервис в настройках или отключите импорт почты.")
		} else {
			fail(w, 409, "nick", "Никнейм занят. Выберите другой.")
		}
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO account_identities(user_id,provider,subject) VALUES($1,$2,$3)", u.ID, provider, subject)
	if errors.As(err, &pg) && pg.Code == "23505" {
		fail(w, 409, "linked", "Аккаунт уже зарегистрирован. Повторите вход.")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if req.UseAvatar && len(avatar) > 0 {
		if _, err = tx.ExecContext(ctx, "INSERT INTO profile_media(user_id,kind,data) VALUES($1,'avatar',$2)", u.ID, avatar); err != nil {
			internal(w, err)
			return
		}
	}
	a.transient(w, "signup", "")
	a.issue(w, r, tx, u)
}

func (a *API) identities(w http.ResponseWriter, r *http.Request, uid int64) error {
	rows, err := a.db.QueryContext(r.Context(), "SELECT provider FROM account_identities WHERE user_id=$1", uid)
	if err != nil {
		return err
	}
	defer rows.Close()
	linked := []string{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return err
		}
		linked = append(linked, name)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	httpx.JSON(w, 200, linked)
	return nil
}

func (a *API) unlink(w http.ResponseWriter, r *http.Request, uid int64) error {
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var password bool
	if err = tx.QueryRowContext(ctx, "SELECT email IS NOT NULL AND password_hash IS NOT NULL FROM accounts WHERE id=$1 FOR UPDATE", uid).Scan(&password); err != nil {
		return err
	}
	var count int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM account_identities WHERE user_id=$1", uid).Scan(&count); err != nil {
		return err
	}
	if !password && count <= 1 {
		fail(w, 409, "last_method", "Сначала добавьте другой способ входа.")
		return nil
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM account_identities WHERE user_id=$1 AND provider=$2", uid, r.PathValue("provider")); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

// Never fetch arbitrary profile URLs or follow redirects to unrelated hosts.
func (p *provider) downloadAvatar(ctx context.Context, raw string) []byte {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return nil
	}
	host := u.Hostname()
	switch host {
	case "cdn.discordapp.com", "avatars.yandex.net", "avatars.mds.yandex.net", "t.me", "telegram.org", "lh3.googleusercontent.com":
	default:
		if !strings.HasSuffix(host, ".userapi.com") && !strings.HasSuffix(host, ".cdn-telegram.org") && !strings.HasSuffix(host, ".vkuserphoto.ru") && !strings.HasSuffix(host, ".telesco.pe") {
			return nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil {
		return nil
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil || len(data) > 4<<20 {
		return nil
	}
	photo, _ := encodeCleanImage(data, 95)
	return photo
}
