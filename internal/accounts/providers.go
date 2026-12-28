package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type selection struct{ Nick, Avatar, Email bool }
type identity struct {
	Subject, Nick, Email, Picture string
	vkAvatarToken                 string // Used only for a new signup, never persisted.
}
type provider struct {
	client   *http.Client
	name     string
	config   oauth2.Config
	verifier *oidc.IDTokenVerifier
	info     string
}

func (a *API) ConfigureOAuth(origin string) error {
	var egress http.RoundTripper
	if raw := strings.TrimSpace(os.Getenv("OAUTH_EGRESS_PROXY")); raw != "" {
		proxy, err := url.Parse(raw)
		if err != nil || proxy.Hostname() == "" || (proxy.Scheme != "http" && proxy.Scheme != "https") {
			return errors.New("OAUTH_EGRESS_PROXY must be an HTTP(S) proxy URL")
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = http.ProxyURL(proxy)
		egress = transport
	}
	a.origin = strings.TrimRight(origin, "/")
	base := strings.TrimRight(os.Getenv("OAUTH_PUBLIC_ORIGIN"), "/")
	if base == "" {
		base = a.origin
	}
	a.providers = make(map[string]*provider)
	for _, name := range []string{"vk", "yandex", "telegram", "google", "discord"} {
		prefix := "OAUTH_" + strings.ToUpper(name)
		id, secret := os.Getenv(prefix+"_CLIENT_ID"), os.Getenv(prefix+"_CLIENT_SECRET")
		if id == "" || (secret == "" && name != "vk") {
			continue
		}
		p := &provider{name: name, config: oauth2.Config{ClientID: id, ClientSecret: secret, RedirectURL: base + "/api/v1/auth/oauth/" + name + "/callback"}}
		p.client = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		if name == "discord" || name == "telegram" {
			p.client.Transport = egress
		}
		ep := &p.config.Endpoint
		ep.AuthStyle = oauth2.AuthStyleInHeader
		var issuer, keys string
		switch name {
		case "google":
			ep.AuthURL = "https://accounts.google.com/o/oauth2/v2/auth"
			ep.TokenURL = "https://oauth2.googleapis.com/token"
			ep.AuthStyle = oauth2.AuthStyleInParams
			issuer, keys = "https://accounts.google.com", "https://www.googleapis.com/oauth2/v3/certs"
		case "telegram":
			issuer = "https://oauth.telegram.org"
			keys = issuer + "/.well-known/jwks.json"
			ep.AuthURL, ep.TokenURL = issuer+"/auth", issuer+"/token"
		case "discord":
			ep.AuthURL, ep.TokenURL = "https://discord.com/oauth2/authorize", "https://discord.com/api/oauth2/token"
			p.info = "https://discord.com/api/v10/users/@me"
		case "yandex":
			ep.AuthURL, ep.TokenURL = "https://oauth.yandex.ru/authorize", "https://oauth.yandex.ru/token"
			p.info = "https://login.yandex.ru/info?format=json"
		case "vk":
			ep.AuthURL, ep.TokenURL = "https://id.vk.ru/authorize", "https://id.vk.ru/oauth2/auth"
			p.info = "https://id.vk.ru/oauth2/user_info"
		}
		if issuer != "" {
			keyset := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), &http.Client{Transport: p.client.Transport, Timeout: 6 * time.Second}), keys)
			verify := &oidc.Config{ClientID: id}
			if name == "telegram" {
				verify.SupportedSigningAlgs = []string{oidc.RS256, oidc.ES256}
			}
			p.verifier = oidc.NewVerifier(issuer, keyset, verify)
		}
		a.providers[name] = p
	}
	return nil
}

func scopes(name string, s selection) []string {
	var out []string
	switch name {
	case "telegram", "google":
		out = []string{"openid"}
		if s.Nick || s.Avatar {
			out = append(out, "profile")
		}
		if name == "google" && s.Email {
			out = append(out, "email")
		}
	case "discord":
		out = []string{"identify"}
		if s.Email {
			out = append(out, "email")
		}
	case "vk":
		if s.Email {
			out = []string{"email"}
		}
	case "yandex":
		if s.Nick {
			out = append(out, "login:info")
		}
		if s.Avatar {
			out = append(out, "login:avatar")
		}
		if s.Email {
			out = append(out, "login:email")
		}
		// An omitted scope requests every permission configured in Yandex.
		if len(out) == 0 {
			out = []string{"login:info"}
		}
	}
	return out
}

func (p *provider) authorize(state, verifier string, s selection) string {
	cfg := p.config
	cfg.Scopes = scopes(p.name, s)
	opts := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(verifier)}
	if p.name == "google" {
		opts = append(opts, oidc.Nonce(state))
	}
	return cfg.AuthCodeURL(state, opts...)
}

func (p *provider) readProvider(req *http.Request, dst any) error {
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("provider refused request")
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(dst)
}

func (p *provider) exchange(ctx context.Context, q url.Values, verifier string, s selection) (identity, error) {
	var result identity
	if p.name == "vk" {
		if q.Get("device_id") == "" {
			return result, errors.New("missing VK device")
		}
		params := url.Values{"client_id": {p.config.ClientID}, "grant_type": {"authorization_code"}, "redirect_uri": {p.config.RedirectURL}, "state": {q.Get("state")}, "device_id": {q.Get("device_id")}, "code_verifier": {verifier}}
		var token struct {
			Access string      `json:"access_token"`
			UserID json.Number `json:"user_id"`
			State  string
		}
		if err := p.postProvider(ctx, p.config.Endpoint.TokenURL+"?"+params.Encode(), "code", q.Get("code"), &token); err != nil {
			return result, err
		}
		if token.State != q.Get("state") || token.Access == "" || token.UserID == "" {
			return result, errors.New("invalid VK exchange")
		}
		result.Subject = token.UserID.String()
		if s.Nick || s.Email || s.Avatar {
			var profile struct {
				User struct {
					ID            json.Number `json:"user_id"`
					First         string      `json:"first_name"`
					Email, Avatar string
				}
			}
			if err := p.postProvider(ctx, p.info+"?client_id="+url.QueryEscape(p.config.ClientID), "access_token", token.Access, &profile); err != nil {
				return result, err
			}
			if profile.User.ID != token.UserID {
				return result, errors.New("VK identity mismatch")
			}
			result.Nick, result.Email, result.Picture = profile.User.First, profile.User.Email, profile.User.Avatar
			if s.Avatar {
				result.vkAvatarToken = token.Access
			}
		}
	} else {
		opts := []oauth2.AuthCodeOption{oauth2.VerifierOption(verifier)}
		if p.name == "telegram" {
			opts = append(opts, oauth2.SetAuthURLParam("client_id", p.config.ClientID))
		}
		token, err := p.config.Exchange(context.WithValue(ctx, oauth2.HTTPClient, p.client), q.Get("code"), opts...)
		if err != nil {
			// Raw OAuth errors can contain the response body and tokens.
			var e *oauth2.RetrieveError
			if errors.As(err, &e) && e.Response != nil {
				log.Printf("OAuth %s token: HTTP %d error=%.64q", p.name, e.Response.StatusCode, e.ErrorCode)
			} else {
				log.Printf("OAuth %s token: %T", p.name, err)
			}
			return result, err
		}
		if p.verifier != nil {
			raw, _ := token.Extra("id_token").(string)
			id, err := p.verifier.Verify(ctx, raw)
			if err != nil {
				log.Printf("OAuth %s ID token verification: %T, missing=%t", p.name, err, raw == "")
				return result, err
			}
			if (p.name == "google" || id.Nonce != "") && id.Nonce != q.Get("state") {
				return result, errors.New("nonce mismatch")
			}
			var c struct {
				Username             string `json:"preferred_username"`
				Name, Picture, Email string
				Verified             json.RawMessage `json:"email_verified"`
			}
			if err = id.Claims(&c); err != nil {
				return result, err
			}
			result = identity{Subject: id.Subject, Nick: c.Username, Picture: c.Picture}
			if result.Nick == "" {
				result.Nick = c.Name
			}
			if p.name == "google" && (string(c.Verified) == "true" || string(c.Verified) == `"true"`) {
				result.Email = c.Email
			}
		} else {
			req, err := http.NewRequestWithContext(ctx, "GET", p.info, nil)
			if err != nil {
				return result, err
			}
			if p.name == "discord" {
				token.SetAuthHeader(req)
				var u struct {
					ID, Username, Avatar, Email string
					Verified                    bool
				}
				if err = p.readProvider(req, &u); err != nil {
					return result, err
				}
				result.Subject, result.Nick = u.ID, u.Username
				if u.Verified {
					result.Email = u.Email
				}
				if u.Avatar != "" {
					result.Picture = "https://cdn.discordapp.com/avatars/" + url.PathEscape(u.ID) + "/" + url.PathEscape(u.Avatar) + ".png?size=256"
				}
			} else {
				req.Header.Set("Authorization", "OAuth "+token.AccessToken)
				var u struct {
					ID, Login string
					Email     string `json:"default_email"`
					Avatar    string `json:"default_avatar_id"`
					Empty     bool   `json:"is_avatar_empty"`
				}
				if err = p.readProvider(req, &u); err != nil {
					return result, err
				}
				result.Subject, result.Nick, result.Email = u.ID, u.Login, u.Email
				if !u.Empty && u.Avatar != "" {
					result.Picture = "https://avatars.yandex.net/get-yapic/" + url.PathEscape(u.Avatar) + "/islands-200"
				}
			}
		}
	}
	if result.Subject == "" {
		return result, errors.New("empty subject")
	}
	if !s.Nick {
		result.Nick = ""
	}
	if !s.Avatar {
		result.Picture = ""
	}
	result.Email = normalize(result.Email)
	if !s.Email || !validEmail(result.Email) {
		result.Email = ""
	}
	return result, nil
}

func (p *provider) postProvider(ctx context.Context, endpoint, key, value string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(url.Values{key: {value}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return p.readProvider(req, dst)
}
