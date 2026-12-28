package accounts

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Try larger versions first, keeping the provider's original URL as fallback.
// 2048 is the largest square power of two within our 8 megapixel limit.
func (p *provider) importAvatar(ctx context.Context, profile identity) []byte {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	var urls []string
	if p.name == "vk" && profile.vkAvatarToken != "" {
		urls = p.vkPhotos(ctx, profile)
	}
	raw := profile.Picture
	if raw != "" {
		switch p.name {
		case "discord":
			base := strings.TrimSuffix(raw, "?size=256")
			urls = append(urls, base+"?size=2048", base+"?size=1024")
		case "yandex":
			urls = append(urls, strings.TrimSuffix(raw, "/islands-200")+"/orig")
		case "google":
			if u, err := url.Parse(raw); err == nil && u.Hostname() == "lh3.googleusercontent.com" {
				u.Path = googlePhotoSize.ReplaceAllString(u.Path, "") + "=s2048-c"
				urls = append(urls, u.String())
			}
		}
		urls = append(urls, raw)
	}
	seen := make(map[string]bool)
	for _, src := range urls {
		if src == "" || seen[src] || ctx.Err() != nil {
			continue
		}
		seen[src] = true
		if data := p.downloadAvatar(ctx, src); len(data) > 0 {
			return data
		}
	}
	return nil
}

var googlePhotoSize = regexp.MustCompile(`=s[0-9]+[-a-zA-Z0-9]*$`)

func (p *provider) vkPhotos(ctx context.Context, profile identity) []string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var reply struct {
		Response []struct {
			ID       json.Number `json:"id"`
			Original string      `json:"photo_max_orig"`
			Large    string      `json:"photo_400"`
			Medium   string      `json:"photo_200"`
		} `json:"response"`
	}
	// Without user_ids VK returns the current token owner.
	const endpoint = "https://api.vk.com/method/users.get?v=5.199&fields=photo_max_orig,photo_400,photo_200"
	if err := p.postProvider(ctx, endpoint, "access_token", profile.vkAvatarToken, &reply); err != nil || len(reply.Response) != 1 {
		return nil
	}
	user := reply.Response[0]
	if user.ID.String() != profile.Subject {
		return nil
	}
	return []string{user.Original, user.Large, user.Medium}
}
