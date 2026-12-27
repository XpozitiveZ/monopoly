package accounts

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

var seedPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

// Keep the URL immutable so cached avatars and recorded games retain their design.
func identicon(w http.ResponseWriter, r *http.Request) {
	seed := r.PathValue("seed")
	if !seedPattern.MatchString(seed) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	fmt.Fprint(w, avatarSVG(seed))
}

func avatarSVG(seed string) string {
	colors := [...]string{"#289F8B", "#408ED0", "#8964C9", "#E06B50", "#619E41", "#CE5688", "#4970BC", "#D1912A", "#338DA0", "#8459A9"}
	hash := digest("avatar:v1:" + seed)
	color := colors[int(hash[0])%len(colors)]
	// Each row uses one of six non-empty, non-solid three-bit masks.
	// Mirror the two outer pixels around the middle column.
	var svg strings.Builder
	fmt.Fprintf(&svg, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" fill="%s"><rect width="100" height="100" fill="#fff"/><rect width="100" height="100" opacity=".11"/>`, color)
	for y := 0; y < 5; y++ {
		mask := 1 + hash[y+1]%6
		for x := 0; x < 5; x++ {
			if mask&(1<<min(x, 4-x)) != 0 {
				fmt.Fprintf(&svg, `<rect x="%d" y="%d" width="13" height="13" rx="1.5"/>`, 15+14*x, 15+14*y)
			}
		}
	}
	svg.WriteString("</svg>")
	return svg.String()
}

func (a *API) shuffleAvatar(w http.ResponseWriter, r *http.Request, uid int64) error {
	_, err := a.db.ExecContext(r.Context(), "UPDATE accounts SET avatar_seed=gen_random_uuid() WHERE id=$1", uid)
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
