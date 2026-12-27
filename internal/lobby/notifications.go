package lobby

import (
	"context"
	"sync"
	"time"

	"github.com/lib/pq"
)

// A notification carries only the room ID. Slow clients coalesce changes and
// always read a fresh, individually filtered snapshot from PostgreSQL.
type subscriptions struct {
	mu    sync.Mutex
	rooms map[string]map[chan struct{}]struct{}
}

func (s *subscriptions) subscribe(id string) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	if s.rooms == nil {
		s.rooms = make(map[string]map[chan struct{}]struct{})
	}
	if s.rooms[id] == nil {
		s.rooms[id] = make(map[chan struct{}]struct{})
	}
	s.rooms[id][ch] = struct{}{}
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.rooms[id], ch)
		if len(s.rooms[id]) == 0 {
			delete(s.rooms, id)
		}
	}
}
func (s *subscriptions) notify(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.rooms[id] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (a *API) Listen(ctx context.Context, dsn string) error {
	l := pq.NewListener(dsn, time.Second, 10*time.Second, nil)
	if err := l.Listen("table_changed"); err != nil {
		l.Close()
		return err
	}
	go func() {
		defer l.Close()
		keepalive := time.NewTicker(30 * time.Second)
		defer keepalive.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-keepalive.C:
				_ = l.Ping()
			case n, ok := <-l.Notify:
				if !ok {
					return
				}
				if n != nil {
					a.sub.notify(n.Extra)
				}
			}
		}
	}()
	return nil
}
