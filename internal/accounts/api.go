// Package accounts implements the cookie-based API used by the Vue client.
package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
	"monopoly/internal/httpx"
)

//go:embed schema.sql
var schema string

const sessionTTL = 30 * 24 * time.Hour

type API struct {
	origin    string
	providers map[string]*provider
	db        *sql.DB
	secure    bool
	send      func(string, string) error
	dummy     []byte
	mu        sync.Mutex
	requests  map[string]int
	resetAt   time.Time
}

type user struct {
	ID          int64   `json:"id"`
	Nick        string  `json:"nick"`
	Email       string  `json:"email,omitempty"`
	Avatar      *string `json:"avatar"`
	Cover       *string `json:"cover"`
	Matches     int     `json:"matches"`
	Wins        int     `json:"wins"`
	PeakCapital int     `json:"peakCapital"`
	Rating      int     `json:"rating"`
}

func New(ctx context.Context, db *sql.DB, secure bool, send func(string, string) error) (*API, error) {
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return nil, err
	}
	dummy, err := hashPassword(rand.Text())
	if err != nil {
		return nil, err
	}
	return &API{db: db, secure: secure, send: send, dummy: dummy}, nil
}

func (a *API) SessionID(r *http.Request) (int64, error) {
	var id int64
	token := sessionDigest(r)
	if token == nil {
		return 0, nil
	}
	err := a.db.QueryRowContext(r.Context(), "SELECT user_id FROM account_sessions WHERE digest=$1 AND expires_at>now()", token).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/auth/oauth/{provider}/start", a.startOAuth)
	mux.HandleFunc("GET /api/v1/auth/oauth/{provider}/callback", a.callback)
	mux.HandleFunc("GET /api/v1/auth/oauth/signup", a.signupPreview)
	mux.HandleFunc("POST /api/v1/auth/oauth/signup", a.finishSignup)
	mux.HandleFunc("GET /api/v1/account/identities", a.signed(a.identities))
	mux.HandleFunc("DELETE /api/v1/account/identities/{provider}", a.signed(a.unlink))
	mux.HandleFunc("POST /api/v1/account/sessions/revoke-others", a.signed(a.revokeOthers))
	mux.HandleFunc("POST /api/v1/auth/register", a.register)
	mux.HandleFunc("POST /api/v1/auth/login", a.login)
	mux.HandleFunc("GET /api/v1/auth/session", a.session)
	mux.HandleFunc("POST /api/v1/auth/logout", a.logout)
	mux.HandleFunc("POST /api/v1/auth/restore", a.restore)
	mux.HandleFunc("POST /api/v1/auth/reset", a.reset)
	mux.HandleFunc("GET /api/v1/profiles/{nick}", a.profile)
	mux.HandleFunc("POST /api/v1/friends/{nick}", a.friend)
	mux.HandleFunc("DELETE /api/v1/friends/{nick}", a.friend)
	mux.HandleFunc("GET /api/v1/media/{id}/{kind}", a.media)
	mux.HandleFunc("GET /api/v1/identicons/{seed}", identicon)
	mux.HandleFunc("POST /api/v1/account/identicon", a.signed(a.shuffleAvatar))
	mux.HandleFunc("PUT /api/v1/account/media/{kind}", a.signed(a.upload))
	mux.HandleFunc("DELETE /api/v1/account/media/{kind}", a.signed(a.upload))
	mux.HandleFunc("POST /api/v1/account/security", a.signed(a.security))
	mux.HandleFunc("GET /api/v1/blocks", a.signed(a.social))
	mux.HandleFunc("PUT /api/v1/blocks/{nick}", a.signed(a.social))
	mux.HandleFunc("DELETE /api/v1/blocks/{nick}", a.signed(a.social))
	mux.HandleFunc("GET /api/v1/messages", a.signed(a.social))
	mux.HandleFunc("GET /api/v1/messages/{nick}", a.signed(a.social))
	mux.HandleFunc("POST /api/v1/messages/{nick}", a.signed(a.social))
	mux.HandleFunc("POST /api/v1/messages/{nick}/read", a.signed(a.social))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodPost {
			// Only JSON writes: cross-origin forms cannot submit authenticated requests.
			if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
				fail(w, 400, "invalid_json", "Ожидается application/json.")
				return
			}
			if r.URL.Path != "/api/v1/auth/logout" && !a.allow(r) {
				w.Header().Set("Retry-After", "60")
				fail(w, 429, "rate_limit", "Повторите попытку через минуту.")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (a *API) allow(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Now().After(a.resetAt) {
		a.requests = make(map[string]int)
		a.resetAt = time.Now().Add(time.Minute)
	}
	key := host + ":" + r.URL.Path
	a.requests[key]++
	limit := 15
	if r.URL.Path == "/api/v1/auth/restore" {
		limit = 3
	}
	return a.requests[key] <= limit
}

func fail(w http.ResponseWriter, status int, code, message string) {
	httpx.JSON(w, status, map[string]string{"code": code, "message": message})
}
func internal(w http.ResponseWriter, err error) {
	log.Printf("accounts: %T: %v", err, err)
	fail(w, 500, "internal", "Ошибка сервера.")
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "invalid_json", "Проверьте формат запроса.")
		return false
	}
	return true
}
func normalize(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
func validEmail(s string) bool {
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == s && len(s) <= 254
}
func validPassword(s, repeat string) bool {
	n := utf8.RuneCountInString(s)
	return s == repeat && n >= 4 && n <= 32
}
func validNick(s string) bool {
	n := utf8.RuneCountInString(s)
	return n >= 2 && n <= 20 && !strings.ContainsAny(s, "/\\") && strings.IndexFunc(s, unicode.IsControl) < 0
}
func digest(s string) []byte { sum := sha256.Sum256([]byte(s)); return sum[:] }

// A 32-character Unicode password may exceed bcrypt's 72-byte input limit.
func passwordInput(s string) []byte {
	return []byte(base64.RawStdEncoding.EncodeToString(digest("monopoly:password:v1:" + s)))
}
func hashPassword(s string) ([]byte, error) {
	return bcrypt.GenerateFromPassword(passwordInput(s), bcrypt.DefaultCost)
}

func sessionDigest(r *http.Request) []byte {
	if c, err := r.Cookie("sid"); err == nil {
		return digest(c.Value)
	}
	return nil
}
func (a *API) cookie(w http.ResponseWriter, token string) {
	age := int(sessionTTL.Seconds())
	if token == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: "sid", Value: token, Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: age})
}

func (a *API) statistics(ctx context.Context, u *user) error {
	return a.db.QueryRowContext(ctx, `SELECT avatar,cover,count(room_id),count(*) FILTER(WHERE won),coalesce(max(capital),0),rating
	FROM account_cards a JOIN accounts USING(id) LEFT JOIN match_results m ON m.user_id=a.id WHERE a.id=$1 GROUP BY avatar,cover,rating`, u.ID).Scan(&u.Avatar, &u.Cover, &u.Matches, &u.Wins, &u.PeakCapital, &u.Rating)
}

// Commit account creation/credential check and session rotation together.
func (a *API) issue(w http.ResponseWriter, r *http.Request, tx *sql.Tx, u user) {
	if !a.createSession(w, r, tx, u.ID) {
		return
	}
	a.writeSession(w, r, u)
}

func (a *API) createSession(w http.ResponseWriter, r *http.Request, tx *sql.Tx, uid int64) bool {
	token := rand.Text()
	ctx := r.Context()
	if _, err := tx.ExecContext(ctx, "DELETE FROM account_sessions WHERE digest=$1 OR expires_at<=now()", sessionDigest(r)); err != nil {
		internal(w, err)
		return false
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO account_sessions VALUES ($1,$2,$3)", digest(token), uid, time.Now().Add(sessionTTL)); err != nil {
		internal(w, err)
		return false
	}
	if err := tx.Commit(); err != nil {
		internal(w, err)
		return false
	}
	a.cookie(w, token)
	return true
}

func (a *API) writeSession(w http.ResponseWriter, r *http.Request, u user) {
	var hasPassword bool
	if err := a.db.QueryRowContext(r.Context(), "SELECT password_hash IS NOT NULL FROM accounts WHERE id=$1", u.ID).Scan(&hasPassword); err != nil {
		internal(w, err)
		return
	}
	if err := a.statistics(r.Context(), &u); err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, 200, struct {
		user
		HasPassword bool `json:"hasPassword"`
	}{u, hasPassword})
}

func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email, Nick, Password, PasswordRetype string
		Accepted                              bool
	}
	if !decode(w, r, &req) {
		return
	}
	u := user{Email: normalize(req.Email), Nick: strings.TrimSpace(req.Nick)}
	switch {
	case !validEmail(u.Email):
		fail(w, 400, "email", "Некорректная электронная почта.")
		return
	case !validNick(u.Nick):
		fail(w, 400, "nick", "Ник должен содержать от 2 до 20 символов без слешей.")
		return
	case !validPassword(req.Password, req.PasswordRetype):
		fail(w, 400, "password", "Пароли должны совпадать и содержать от 4 до 32 символов.")
		return
	case !req.Accepted:
		fail(w, 400, "rules", "Примите правила сайта.")
		return
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		internal(w, err)
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(r.Context(), "INSERT INTO accounts(email,nick,nick_key,password_hash) VALUES ($1,$2,$3,$4) RETURNING id", u.Email, u.Nick, normalize(u.Nick), hash).Scan(&u.ID)
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Code == "23505" {
		fail(w, 409, "account_exists", "Почта или ник уже заняты.")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	a.issue(w, r, tx, u)
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var req struct{ Email, Password string }
	if !decode(w, r, &req) {
		return
	}
	var u user
	var hash []byte
	err := a.db.QueryRowContext(r.Context(), "SELECT id,nick,email,password_hash FROM accounts WHERE email=$1 AND password_hash IS NOT NULL", normalize(req.Email)).Scan(&u.ID, &u.Nick, &u.Email, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		hash = a.dummy
	} else if err != nil {
		internal(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword(hash, passwordInput(req.Password)) != nil || u.ID == 0 {
		invalidLogin(w)
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	// A concurrent password reset must not leave a session for the old password.
	err = tx.QueryRowContext(r.Context(), "SELECT id FROM accounts WHERE id=$1 AND password_hash=$2 AND email=$3 FOR SHARE", u.ID, hash, u.Email).Scan(&u.ID)
	if errors.Is(err, sql.ErrNoRows) {
		invalidLogin(w)
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	a.issue(w, r, tx, u)
}
func invalidLogin(w http.ResponseWriter) {
	fail(w, 401, "invalid_credentials", "Неверная почта или пароль.")
}

func (a *API) session(w http.ResponseWriter, r *http.Request) {
	var u user
	err := a.db.QueryRowContext(r.Context(), `SELECT id,nick,coalesce(email,'') FROM accounts JOIN account_sessions ON user_id=id
 WHERE digest=$1 AND expires_at>now()`, sessionDigest(r)).Scan(&u.ID, &u.Nick, &u.Email)
	if errors.Is(err, sql.ErrNoRows) {
		httpx.JSON(w, 200, nil)
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	a.writeSession(w, r, u)
}
func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	if _, err := a.db.ExecContext(r.Context(), "DELETE FROM account_sessions WHERE digest=$1", sessionDigest(r)); err != nil {
		internal(w, err)
		return
	}
	a.cookie(w, "")
	w.WriteHeader(204)
}
func (a *API) profile(w http.ResponseWriter, r *http.Request) {
	var u user
	err := a.db.QueryRowContext(r.Context(), "SELECT id,nick FROM accounts WHERE nick_key=$1", normalize(r.PathValue("nick"))).Scan(&u.ID, &u.Nick)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "not_found", "Игрок не найден.")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if err := a.statistics(r.Context(), &u); err != nil {
		internal(w, err)
		return
	}
	a.writeProfile(w, r, u)
}
