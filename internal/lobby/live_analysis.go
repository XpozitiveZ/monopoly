package lobby

import (
	"context"
	"sync"
	"time"

	"monopoly/internal/analysis"
	"monopoly/internal/game"
)

const liveRuns = 128

type liveJob struct {
	key      string
	position *game.State
	at       time.Time
	done     chan struct{}
	result   *analysis.Forecast
	cancel   context.CancelFunc
}
type audience struct {
	count  int
	latest int64
	job    *liveJob
}
type liveQueue struct {
	mu      sync.Mutex
	rooms   map[string]*audience
	pending []string
	wake    chan struct{}
	running bool
}

func (q *liveQueue) busy() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.running || len(q.pending) > 0
}

func newLiveQueue() *liveQueue {
	return &liveQueue{rooms: map[string]*audience{}, wake: make(chan struct{}, 1)}
}

func (q *liveQueue) watch(id string) func() {
	q.mu.Lock()
	defer q.mu.Unlock()
	a := q.rooms[id]
	if a == nil {
		a = &audience{}
		q.rooms[id] = a
	}
	a.count++
	return func() {
		q.mu.Lock()
		defer q.mu.Unlock()
		a.count--
		if a.count == 0 {
			if a.job != nil && a.job.cancel != nil {
				a.job.cancel()
			}
			delete(q.rooms, id)
		}
	}
}

// All spectators of a room await the same immutable result. Only the newest
// position per room may remain in the queue, even during bursts of commands.
func (q *liveQueue) submit(g *game.State, at time.Time) *liveJob {
	v, key, err := analysis.Snapshot(g, at, analysis.View{Seat: -1})
	if err != nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	a := q.rooms[g.Room]
	if a == nil || a.latest > g.Version {
		return nil
	}
	a.latest = g.Version
	if a.job != nil {
		if a.job.key == key {
			return a.job
		}
		if a.job.cancel != nil {
			a.job.cancel()
		}
	}
	a.job = &liveJob{key: key, position: v, at: at, done: make(chan struct{})}
	for _, id := range q.pending {
		if id == g.Room {
			return a.job
		}
	}
	q.pending = append(q.pending, g.Room)
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return a.job
}
func (q *liveQueue) run(ctx context.Context) {
	for ctx.Err() == nil {
		q.mu.Lock()
		if len(q.pending) == 0 {
			q.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-q.wake:
			}
			continue
		}
		id := q.pending[0]
		q.pending = q.pending[1:]
		a := q.rooms[id]
		if a == nil || a.job == nil {
			q.mu.Unlock()
			continue
		}
		job := a.job
		q.running = true
		work, cancel := context.WithTimeout(ctx, 3*time.Second)
		job.cancel = cancel
		q.mu.Unlock()
		f, err := (analysis.Config{Runs: liveRuns, Seed: 42}).Evaluate(work, job.position, job.at)
		cancel()
		if err == nil && f.Completed >= liveRuns*9/10 {
			job.result = &f
		}
		close(job.done)
		q.mu.Lock()
		q.running = false
		q.mu.Unlock()
	}
}
