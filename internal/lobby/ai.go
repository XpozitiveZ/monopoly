package lobby

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strconv"
	"time"

	"monopoly/internal/botai"
	"monopoly/internal/game"
)

type chatJob struct {
	room string
	seat int
	line botai.Line
}

func callLimit(key string, def int) int {
	n, err := strconv.Atoi(os.Getenv(key))
	if err != nil {
		return def
	}
	return max(0, n)
}

// Reserve before sending. Count failures too: the provider may have processed
// a timed out call. A short advisory lock serializes the shared daily budget.
func (a *API) ask(ctx context.Context, g *game.State, i int, in botai.Input) (botai.Answer, error) {
	var answer botai.Answer
	model := g.Players[i].BotModel
	if !a.enabled(model) || model == localModel {
		return answer, errors.New("model unavailable")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return answer, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(62387192)"); err != nil {
		return answer, err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO bot_calls(room_id,seat,model,chat)
 SELECT $1,$2,$3,$4 WHERE
 (SELECT count(*) FROM bot_calls WHERE created_at>=date_trunc('day',now()))<$5
 AND (SELECT count(*) FROM bot_calls WHERE room_id=$1)<$6
 AND (SELECT count(*) FROM bot_calls WHERE room_id=$1 AND seat=$2)<$7
 AND (NOT $4 OR NOT EXISTS(SELECT FROM bot_calls WHERE room_id=$1 AND seat=$2 AND chat AND created_at>now()-interval '4 seconds'))
 RETURNING id`, g.Room, i, model, in.Chat != nil, callLimit("APIMIRA_DAILY_CALLS", 2000), callLimit("APIMIRA_MATCH_CALLS", 500), callLimit("APIMIRA_BOT_CALLS", 180)).Scan(&id)
	if err != nil {
		return answer, err
	}
	if err = tx.Commit(); err != nil {
		return answer, err
	}
	if in.Chat == nil {
		// Negotiations use verified terms and current holdings, not speculative
		// notes from an earlier turn that may contradict the actual board.
		if g.Deal == nil {
			err = a.db.QueryRowContext(ctx, "SELECT note FROM bot_memory WHERE room_id=$1 AND seat=$2", g.Room, i).Scan(&in.Memory)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return answer, err
			}
		}
		var raw []byte
		partner := -1
		if g.Deal != nil {
			partner = g.Deal.From
		}
		e := a.db.QueryRowContext(ctx, "SELECT terms FROM bot_quotes WHERE room_id=$1 AND seat=$2 AND valid_round>=$3 AND ($4=-1 OR partner=$4) ORDER BY valid_round DESC,partner LIMIT 1", g.Room, i, g.Round, partner).Scan(&raw)
		var quote botai.Terms
		if e == nil && json.Unmarshal(raw, &quote) == nil {
			in.SetQuote(quote, g.Deal)
		}
	}
	answer, usage, err := a.ai.Ask(ctx, model, in)
	if err == nil && in.Chat == nil {
		_, err = in.Action(answer)
	}
	status := "ok"
	if err != nil {
		status = "failed"
		log.Printf("bot %s: %v", model, err)
	}
	record, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	if _, e := a.db.ExecContext(record, "UPDATE bot_calls SET input_tokens=$2,output_tokens=$3,status=$4 WHERE id=$1", id, usage.Input, usage.Output, status); e != nil {
		log.Printf("bot usage: %v", e)
	}
	return answer, err
}

func humanPlaying(g *game.State) bool {
	for i, p := range g.Players {
		if p.BotModel == "" && g.Active(i) {
			return true
		}
	}
	return false
}

// A lease reserves just this decision. Any non-chat change invalidates the
// ticket. If the worker disappears the next clock check plays locally.
func (a *API) beginDecision(ctx context.Context, tx *sql.Tx, g *game.State, now time.Time) (bool, error) {
	i := g.Actor()
	if !a.enabled(g.Players[i].BotModel) || !humanPlaying(g) {
		return false, nil
	}
	opts := botai.Options(g)
	if len(opts) < 2 {
		return false, nil
	}
	until := now.Add(11 * time.Second)
	if d := g.NextDeadline(); d != nil && d.Add(-1200*time.Millisecond).Before(until) {
		until = d.Add(-1200 * time.Millisecond)
	}
	if until.Sub(now) < time.Second {
		return false, nil
	}
	select {
	case a.aiSlots <- struct{}{}:
	default:
		return false, nil
	}
	ticket := rand.Text()
	_, err := tx.ExecContext(ctx, "UPDATE games SET bot_ticket=$2,next_check=$3 WHERE room_id=$1", g.Room, ticket, until.Add(500*time.Millisecond))
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		<-a.aiSlots
		return false, err
	}
	go func() {
		defer func() { <-a.aiSlots }()
		work, cancel := context.WithDeadline(ctx, until)
		defer cancel()
		input := botai.NewInput(g, i, opts, nil, now)
		ans, e := a.ask(work, g, i, input)
		act, invalid := input.Action(ans)
		if e != nil || invalid != nil {
			act = game.Action{}
			ans = botai.Answer{}
		}
		if err := a.finishDecision(ctx, g.Room, ticket, i, act, ans); err != nil {
			log.Printf("bot decision: %v", err)
		}
	}()
	return true, nil
}

func (a *API) finishDecision(ctx context.Context, id, ticket string, i int, act game.Action, ans botai.Answer) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var valid bool
	if err = tx.QueryRowContext(ctx, "SELECT coalesce(bot_ticket=$2,false) FROM games WHERE room_id=$1 FOR UPDATE", id, ticket).Scan(&valid); err != nil || !valid {
		return err
	}
	g, err := readGame(ctx, tx, id, false)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if !botTurn(g) || g.Actor() != i {
		return nil
	}
	// A general turn may contain negotiations with several people. Do not
	// forward free text from that context to a newly selected partner.
	var peer *int
	if act.Type == "decline" && g.Deal != nil {
		peer = &g.Deal.From
	}
	if g.Expire(now) {
		err = save(ctx, tx, g, nil, "automatic")
	} else if act.Type == "" || g.Apply(i, act, now) != nil {
		err = playBot(ctx, tx, g, now)
	} else {
		if act.Type == "accept" {
			if _, err = tx.ExecContext(ctx, "DELETE FROM bot_quotes WHERE room_id=$1 AND (seat=$2 OR partner=$2)", id, i); err != nil {
				return err
			}
		}
		if act.Type == "propose" {
			g.Players[i].LastOfferRound = g.Round
		}
		err = saveDecision(ctx, tx, g, i, act)
		if err == nil && ans.Memory != "" && g.Phase != "finished" {
			_, err = tx.ExecContext(ctx, `INSERT INTO bot_memory(room_id,seat,note) VALUES($1,$2,$3)
    ON CONFLICT(room_id,seat) DO UPDATE SET note=excluded.note`, id, i, ans.Memory)
		}
		if err == nil && peer != nil && ans.Message != "" && !g.Teams && g.Players[*peer].BotModel == "" {
			g.Append(game.Message{Player: &i, Recipient: peer, Channel: "private", Chat: true, Text: ans.Message})
			err = save(ctx, tx, g, &i, "")
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (a *API) chatWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-a.chatJobs:
			if err := a.reply(ctx, job); err != nil && !errors.Is(err, sql.ErrNoRows) {
				log.Printf("bot chat: %v", err)
			}
		}
	}
}

func (a *API) reply(ctx context.Context, j chatJob) error {
	g, err := readGame(ctx, a.db, j.room, false)
	if err != nil {
		return err
	}
	if g.Phase == "finished" || !g.Active(j.seat) || !g.Active(j.line.From) {
		return nil
	}
	work, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	ans, err := a.ask(work, g, j.seat, botai.NewInput(g, j.seat, nil, &j.line, time.Now()))
	if err != nil || ans.Message == "" {
		return err
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	g, err = readGame(ctx, tx, j.room, true)
	if err != nil {
		return err
	}
	if g.Phase == "finished" || !g.Active(j.seat) || !g.Active(j.line.From) {
		return nil
	}
	msg := game.Message{Chat: true, Player: &j.seat, Channel: j.line.Channel, Text: ans.Message}
	if msg.Channel == "private" {
		msg.Recipient = &j.line.From
	}
	if q := ans.Offer; q != nil && q.To == j.line.From && len(q.Give.Fields)+len(q.Receive.Fields) > 0 {
		_, err = tx.ExecContext(ctx, `INSERT INTO bot_quotes(room_id,seat,partner,terms,valid_round) VALUES($1,$2,$3,$4,$5)
		  ON CONFLICT(room_id,seat,partner) DO UPDATE SET terms=excluded.terms,valid_round=excluded.valid_round`, j.room, j.seat, j.line.From, encode(q), g.Round+1)
		if err != nil {
			return err
		}
	}
	g.Append(msg)
	if err = save(ctx, tx, g, &j.seat, ""); err != nil {
		return err
	}
	return tx.Commit()
}
