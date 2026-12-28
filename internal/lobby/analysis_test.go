package lobby

import (
	"monopoly/internal/game"
	"testing"
	"time"
)

func TestSharedLiveForecast(t *testing.T) {
	q := newLiveQueue()
	now := time.Now()
	g := game.New("id", make([]game.Player, 2), false, true, 0, 75, now)
	if q.submit(g, now) != nil {
		t.Fatal("computed without spectators")
	}
	leave1, leave2 := q.watch(g.Room), q.watch(g.Room)
	job := q.submit(g, now)
	g.Version++
	g.Messages = []game.Message{{Chat: true, Text: "private"}}
	if job == nil || q.submit(g, now) != job {
		t.Fatal("duplicate simulation")
	}
	g.Version++
	g.Players[0].Balance += 500
	next := q.submit(g, now)
	if next == job || len(q.pending) != 1 {
		t.Fatal("did not coalesce pending work")
	}
	leave1()
	go q.run(t.Context())
	select {
	case <-next.done:
		if next.result == nil || next.result.Completed != liveRuns {
			t.Fatal(next.result)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("no result")
	}
	leave2()
	if q.submit(g, now) != nil {
		t.Fatal("room not detached")
	}
}

func TestRestoreLots(t *testing.T) {
	at := time.Now()
	g := game.New("id", make([]game.Player, 3), false, true, 0, 75, at)
	g.Configure("disposition", "", 0)
	first := encode(g)
	f := replayFrame{view: project(g, -1), Lots: []replayLot{{Index: 1, Owner: 2, Level: 3}, {Index: 3, Owner: 1, Mortgaged: true, Turns: 6}}}
	f.Fields = nil
	v, _, err := restoreFrame([]byte(first), []byte(encode(f)))
	if err != nil {
		t.Fatal(err)
	}
	if v.Fields[5].Owner != nil || *v.Fields[1].Owner != 2 || v.Fields[1].Level != 3 || *v.Fields[3].Owner != 1 || v.Fields[3].MortgageTurns != 6 {
		t.Fatal("wrong replay ownership")
	}
}
