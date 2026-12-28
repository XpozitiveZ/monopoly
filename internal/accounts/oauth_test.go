package accounts

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
)

func TestOAuthScopes(t *testing.T) {
	for _, tc := range []struct{ name, min, all string }{
		{"vk", "", "email"}, {"yandex", "login:info", "login:info login:avatar login:email"},
		{"telegram", "openid", "openid profile"}, {"google", "openid", "openid profile email"}, {"discord", "identify", "identify email"},
	} {
		if strings.Join(scopes(tc.name, selection{}), " ") != tc.min || strings.Join(scopes(tc.name, selection{true, true, true}), " ") != tc.all {
			t.Fatal(tc.name)
		}
	}
}

func TestExchanges(t *testing.T) {
	t.Setenv("OAUTH_EGRESS_PROXY", "")
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"vk", "discord", "yandex", "google", "telegram"} {
		t.Run(name, func(t *testing.T) {
			prefix := "OAUTH_" + strings.ToUpper(name)
			t.Setenv(prefix+"_CLIENT_ID", "id")
			t.Setenv(prefix+"_CLIENT_SECRET", "secret")
			a := new(API)
			a.ConfigureOAuth("https://game.example")
			p := a.providers[name]
			idToken, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"sub": "42", "aud": "id", "iss": "https://issuer.example", "exp": time.Now().Add(time.Minute).Unix(), "nonce": "state", "name": "Tester", "email": "a@example.org", "email_verified": true}).SignedString(key)
			if err != nil {
				t.Fatal(err)
			}
			if p.verifier != nil {
				p.verifier = oidc.NewVerifier("https://issuer.example", &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}, &oidc.Config{ClientID: "id"})
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/token" {
					if name == "telegram" {
						id, secret, ok := r.BasicAuth()
						if !ok || id != "id" || secret != "secret" || r.PostFormValue("client_id") != "id" {
							t.Error("expected Telegram Basic auth and client_id in form")
						}
					}
					if r.FormValue("code_verifier") != "verifier" || r.FormValue("code") != "code" {
						t.Error("missing PKCE or code")
					}
					json.NewEncoder(w).Encode(map[string]any{"access_token": "token", "state": "state", "user_id": 42, "id_token": idToken, "token_type": "Bearer"})
					return
				}
				switch name {
				case "vk":
					fmt.Fprint(w, `{"user":{"user_id":"42","first_name":"Tester","email":"a@example.org"}}`)
				case "discord":
					fmt.Fprint(w, `{"id":"42","username":"Tester","email":"a@example.org","verified":true}`)
				case "yandex":
					fmt.Fprint(w, `{"id":"42","login":"Tester","default_email":"a@example.org"}`)
				default:
					t.Error("unexpected profile request")
				}
			}))
			defer server.Close()
			p.config.Endpoint.TokenURL = server.URL + "/token"
			p.info = server.URL + "/info"
			q := url.Values{"state": {"state"}, "code": {"code"}, "device_id": {"device"}}
			got, err := p.exchange(t.Context(), q, "verifier", selection{Nick: true, Email: true})
			if err != nil || got.Subject != "42" || got.Nick != "Tester" || (name == "telegram") != (got.Email == "") {
				t.Fatal(got, err)
			}
			got, err = p.exchange(t.Context(), q, "verifier", selection{})
			if err != nil || got != (identity{Subject: "42"}) {
				t.Fatal("unrequested data", got, err)
			}
			if p.verifier != nil {
				q.Set("state", "incorrect")
				if _, err = p.exchange(t.Context(), q, "verifier", selection{}); err == nil {
					t.Fatal("nonce mismatch accepted")
				}
			}
		})
	}
}

func TestServiceAccount(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires isolated database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a, err := New(t.Context(), db, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("OAUTH_DISCORD_CLIENT_ID", "test")
	t.Setenv("OAUTH_DISCORD_CLIENT_SECRET", "test")
	a.ConfigureOAuth("http://localhost")
	p := a.providers["discord"]
	subject := rand.Text()
	nick := "Test" + rand.Text()[:10]
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/token" {
			fmt.Fprint(w, `{"access_token":"token","token_type":"Bearer"}`)
			return
		}
		fmt.Fprintf(w, `{"id":"%s","username":"%s","email":null}`, subject, nick)
	}))
	defer server.Close()
	p.config.Endpoint.TokenURL = server.URL + "/token"
	p.info = server.URL + "/info"
	defer db.Exec("DELETE FROM accounts WHERE nick=$1", nick)
	h := a.Handler()
	call := func(method, path, data string, status int, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		for _, c := range cookies {
			req.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w
	}
	cookie := func(w *httptest.ResponseRecorder, name string) *http.Cookie {
		for _, c := range w.Result().Cookies() {
			if c.Name == name && c.Value != "" {
				return c
			}
		}
		t.Fatalf("no %s; %s", name, w.Header().Get("Location"))
		return nil
	}
	flow := func(link bool, session ...*http.Cookie) *httptest.ResponseRecorder {
		start := call("POST", "auth/oauth/discord/start", fmt.Sprintf(`{"imports":{"nick":true,"email":true},"link":%t}`, link), 200, session...)
		var auth struct{ URL string }
		json.Unmarshal(start.Body.Bytes(), &auth)
		u, err := url.Parse(auth.URL)
		if err != nil || u.Query().Get("code_challenge_method") != "S256" {
			t.Fatal(auth, err)
		}
		if link && u.Query().Get("scope") != "identify" {
			t.Fatal("link requested email")
		}
		path := "auth/oauth/discord/callback?code=ok&state=" + u.Query().Get("state")
		if !strings.HasSuffix(call("GET", path, "", 303).Header().Get("Location"), "expired") {
			t.Fatal("wrong browser accepted")
		}
		jar := append(session, cookie(start, "oauth"))
		res := call("GET", path, "", 303, jar...)
		if !strings.HasSuffix(call("GET", path, "", 303, jar...).Header().Get("Location"), "expired") {
			t.Fatal("callback replay")
		}
		return res
	}
	pending := cookie(flow(false), "signup")
	preview := call("GET", "auth/oauth/signup", "", 200, pending)
	if !strings.Contains(preview.Body.String(), nick) {
		t.Fatal(preview.Body.String())
	}
	signup := fmt.Sprintf(`{"nick":"%s","accepted":true,"useEmail":true}`, nick)
	registered := call("POST", "auth/oauth/signup", signup, 200, pending)
	if strings.Contains(registered.Body.String(), `"email"`) || !strings.Contains(registered.Body.String(), `"hasPassword":false`) {
		t.Fatal(registered.Body.String())
	}
	call("POST", "auth/oauth/signup", signup, 410, pending)
	first := cookie(registered, "sid")
	call("DELETE", "account/identities/discord", "", 409, first)
	second := cookie(flow(false), "sid")
	call("POST", "account/security", `{"password":"demo","passwordRetype":"demo"}`, 400, first)
	call("POST", "account/security", fmt.Sprintf(`{"email":"%s@example.org"}`, nick), 200, first)
	check := func(c *http.Cookie, active bool) {
		t.Helper()
		if strings.Contains(call("GET", "auth/session", "", 200, c).Body.String(), nick) != active {
			t.Fatalf("expected session active=%v", active)
		}
	}
	check(first, true)
	check(second, true)
	call("POST", "account/sessions/revoke-others", "{}", 200, first)
	check(first, true)
	check(second, false)
	third := cookie(flow(false), "sid")
	call("POST", "account/security", `{"password":"demo","passwordRetype":"demo"}`, 200, first)
	check(first, true)
	check(third, false)
	newEmail := strings.ToLower(nick) + "-changed@example.org"
	other := cookie(flow(false), "sid")
	call("POST", "account/security", fmt.Sprintf(`{"email":"%s"}`, newEmail), 403, first)
	call("POST", "account/security", fmt.Sprintf(`{"email":"%s","currentPassword":"demo"}`, newEmail), 200, first)
	check(first, true)
	check(other, true)
	fromPassword := cookie(call("POST", "auth/login", fmt.Sprintf(`{"email":"%s","password":"demo"}`, newEmail), 200), "sid")
	call("POST", "account/security", `{"currentPassword":"demo","password":"next","passwordRetype":"next"}`, 200, first)
	check(first, true)
	check(other, false)
	check(fromPassword, false)
	call("DELETE", "account/identities/discord", "", 204, first)
	if !strings.Contains(flow(true, first).Header().Get("Location"), "linked") {
		t.Fatal("link failed")
	}
	if !strings.Contains(call("GET", "account/identities", "", 200, first).Body.String(), "discord") {
		t.Fatal("identity missing")
	}
}

func TestOAuthEgress(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			t.Errorf("expected CONNECT, got %s", r.Method)
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxy.Close()
	t.Setenv("OAUTH_EGRESS_PROXY", proxy.URL)
	for _, name := range []string{"DISCORD", "TELEGRAM", "GOOGLE", "VK", "YANDEX"} {
		t.Setenv("OAUTH_"+name+"_CLIENT_ID", "id")
		t.Setenv("OAUTH_"+name+"_CLIENT_SECRET", "secret")
	}
	a := new(API)
	if err := a.ConfigureOAuth("https://game.example"); err != nil {
		t.Fatal(err)
	}
	for name, p := range a.providers {
		if name != "discord" && name != "telegram" {
			if p.client.Transport != nil {
				t.Errorf("unexpected proxy for %s", name)
			}
			continue
		}
		_, err := p.client.Get("https://oauth.invalid")
		if err == nil || !strings.Contains(err.Error(), "Bad Gateway") {
			t.Errorf("%s: expected proxy rejection, got %v", name, err)
		}
	}
	t.Setenv("OAUTH_EGRESS_PROXY", "invalid")
	if a.ConfigureOAuth("") == nil {
		t.Fatal("invalid proxy accepted")
	}
}
