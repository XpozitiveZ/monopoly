package accounts

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPasswordLength(t *testing.T) {
	for _, s := range []string{"demo", "тест", strings.Repeat("a", 32)} {
		if !validPassword(s, s) {
			t.Fatal("valid password rejected")
		}
	}
	for _, s := range []string{"", "abc", "три", strings.Repeat("a", 33)} {
		if validPassword(s, s) {
			t.Fatal("invalid password accepted")
		}
	}
	if validPassword("demo", "Demo") {
		t.Fatal("mismatch accepted")
	}
}

func TestInvalidRequests(t *testing.T) {
	h := new(API).Handler()
	for _, body := range []string{`{}`, `{"email":"bad"}`, `{}{}`, `{"unknown":true}`, strings.Repeat("x", 9000)} {
		r := httptest.NewRequest("POST", "/api/v1/auth/register", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatalf("status: %d", w.Code)
		}
	}
}

func TestSessionLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to an isolated PostgreSQL database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	email := strings.ToLower(rand.Text()) + "@example.org"
	nick := "Игрок" + rand.Text()[:8]
	tokens := make(chan string, 1)
	a, err := New(t.Context(), db, true, func(_ string, token string) error { tokens <- token; return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec("DELETE FROM accounts WHERE email=$1", email)
	h := a.Handler()
	call := func(path, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: got %d expected %d: %s", path, w.Code, status, w.Body.String())
		}
		return w
	}
	guest := func(c *http.Cookie) {
		t.Helper()
		if strings.TrimSpace(call("auth/session", "", c, 200).Body.String()) != "null" {
			t.Fatal("expected guest")
		}
	}
	guest(nil)
	password := strings.Repeat("🟢", 30)
	registration := `{"email":"` + email + `","nick":"` + nick + `","password":"` + password + `","passwordRetype":"` + password + `","accepted":true}`
	w := call("auth/register", registration, nil, 200)
	cookie := w.Result().Cookies()[0]
	if cookie.Name != "sid" || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("cookie flags")
	}
	var u user
	if json.Unmarshal(w.Body.Bytes(), &u) != nil || u.ID == 0 || u.Nick != nick || strings.Contains(w.Body.String(), "password") {
		t.Fatal("invalid public user")
	}
	if u.Avatar == nil || !strings.HasPrefix(*u.Avatar, "/api/v1/identicons/") {
		t.Fatal("missing default avatar")
	}
	original := *u.Avatar
	icon := call(strings.TrimPrefix(original, "/api/v1/"), "", nil, 200)
	if icon.Header().Get("Content-Type") != "image/svg+xml" || !strings.Contains(icon.Body.String(), "<svg ") {
		t.Fatal("invalid image")
	}
	call("identicons/invalid", "", nil, 404)
	call("account/identicon", "{}", nil, 401)
	call("account/identicon", "{}", cookie, 204)
	if err = json.Unmarshal(call("auth/session", "", cookie, 200).Body.Bytes(), &u); err != nil || u.Avatar == nil || *u.Avatar == original {
		t.Fatal("avatar not changed", err)
	}
	shuffled := *u.Avatar
	call("auth/register", strings.Replace(registration, email, "new-"+email, 1), nil, 409)
	call("auth/register", strings.Replace(registration, nick, "other", 1), nil, 409)
	if !strings.Contains(call("auth/session", "", cookie, 200).Body.String(), email) {
		t.Fatal("missing session")
	}
	if strings.Contains(call("profiles/"+strings.ToLower(nick), "", nil, 200).Body.String(), "email") {
		t.Fatal("email in profile")
	}
	call("auth/logout", "{}", cookie, 204)
	guest(cookie)
	login := `{"email":"` + strings.ToUpper(email) + `","password":"` + password + `"}`
	call("auth/login", strings.Replace(login, password, password+"x", 1), nil, 401)
	cookie = call("auth/login", login, nil, 200).Result().Cookies()[0]
	call("auth/restore", `{"email":"`+email+`"}`, nil, 200)
	var token string
	select {
	case token = <-tokens:
	case <-time.After(time.Second):
		t.Fatal("no recovery mail")
	}
	reset := `{"token":"` + token + `","password":"new-passphrase","passwordRetype":"new-passphrase"}`
	call("auth/reset", reset, nil, 204)
	call("auth/reset", reset, nil, 400)
	guest(cookie)
	call("auth/login", login, nil, 401)
	newSession := call("auth/login", strings.Replace(login, password, "new-passphrase", 1), nil, 200).Result().Cookies()[0]
	call("account/security", `{"currentPassword":"incorrect","password":"changed-pass","passwordRetype":"changed-pass"}`, newSession, 403)
	call("account/security", `{"currentPassword":"new-passphrase","password":"changed-pass","passwordRetype":"changed-pass"}`, newSession, 200)
	call("auth/login", strings.Replace(login, password, "new-passphrase", 1), nil, 401)
	for range 2 {
		var buf bytes.Buffer
		if err = png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("PUT", "/api/v1/account/media/avatar", &buf)
		r.AddCookie(newSession)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 204 {
			t.Fatal("avatar", w.Body.String())
		}
	}
	if !strings.Contains(call("auth/session", "", newSession, 200).Body.String(), "/api/v1/media/") {
		t.Fatal("missing avatar")
	}
	remove := httptest.NewRequest("DELETE", "/api/v1/account/media/avatar", nil)
	remove.AddCookie(newSession)
	response := httptest.NewRecorder()
	h.ServeHTTP(response, remove)
	if response.Code != 204 || !strings.Contains(call("auth/session", "", newSession, 200).Body.String(), shuffled) {
		t.Fatal("default avatar not restored")
	}
	if _, err = db.Exec("UPDATE account_sessions SET expires_at=now() WHERE digest=$1", digest(newSession.Value)); err != nil {
		t.Fatal(err)
	}
	guest(newSession)
}
