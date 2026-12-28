package analysis

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"time"

	"monopoly/internal/game"
)

// View specifies who may use a snapshot. Replay is only for a completed
// match whose access was already checked by the caller.
type View struct {
	Seat   int
	Replay bool
}

// Snapshot takes an anonymous detached copy and produces a key independent
// of chat, account identities and transport versions. Cache callers must
// additionally scope keys by match, audience, seed and simulation budget.
func Snapshot(g *game.State, at time.Time, view View) (*game.State, string, error) {
	if err := validate(g, at); err != nil {
		return nil, "", err
	}
	if view.Seat < -1 || view.Seat >= len(g.Players) {
		return nil, "", fmt.Errorf("unknown seat")
	}
	if d := g.Deal; d != nil && !view.Replay && view.Seat != d.From && view.Seat != d.To {
		return nil, "", ErrHiddenTrade
	}
	v := g.Fork(rand.New(rand.NewPCG(0, 0)).IntN)
	v.Version = 0
	for i := range v.Players {
		// Connection flags themselves never affect decisions with timers on.
		if v.Timers {
			v.Players[i].Connected = true
		}
	}
	// A chat message is not a new game position. The scheduler evaluates at
	// the original frame time and refreshes timed positions separately.
	data, err := json.Marshal(struct {
		Algorithm string
		State     *game.State
	}{Version, v})
	if err != nil {
		return nil, "", err
	}
	return v, fmt.Sprintf("%x", sha256.Sum256(data)), nil
}
