package accounts

import (
	"bytes"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"strings"
	"testing"
)

type avatarTransport func(*http.Request) (*http.Response, error)

func (f avatarTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAvatarImport(t *testing.T) {
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 400, 400)), nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, raw, want string }{
		{"vk", "https://a.userapi.com/small", "https://a.userapi.com/original"},
		{"discord", "https://cdn.discordapp.com/avatars/1/a.png?size=256", "https://cdn.discordapp.com/avatars/1/a.png?size=2048"},
		{"yandex", "https://avatars.yandex.net/get-yapic/1/islands-200", "https://avatars.yandex.net/get-yapic/1/orig"},
		{"google", "https://lh3.googleusercontent.com/a/id=s96-c", "https://lh3.googleusercontent.com/a/id=s2048-c"},
		{"telegram", "https://cdn4.telesco.pe/file", "https://cdn4.telesco.pe/file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, fallback := range []bool{false, true} {
				p := provider{name: tc.name, client: &http.Client{}}
				profile := identity{Subject: "42", Picture: tc.raw}
				if tc.name == "vk" {
					profile.vkAvatarToken = "test"
				}
				var first string
				p.client.Transport = avatarTransport(func(r *http.Request) (*http.Response, error) {
					if r.URL.Host == "api.vk.com" {
						if r.PostFormValue("access_token") != "test" || r.URL.Query().Has("access_token") {
							t.Error("wrong token transport")
						}
						return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"response":[{"id":42,"photo_max_orig":"https://a.userapi.com/original"}]}`))}, nil
					}
					if first == "" {
						first = r.URL.String()
					}
					if fallback && r.URL.String() != tc.raw {
						return &http.Response{StatusCode: 404, Body: http.NoBody}, nil
					}
					return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(photo.Bytes()))}, nil
				})
				data := p.importAvatar(t.Context(), profile)
				cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
				if err != nil || cfg.Width != 400 || first != tc.want {
					t.Fatalf("first=%s fallback=%t err=%v", first, fallback, err)
				}
			}
		})
	}
}
