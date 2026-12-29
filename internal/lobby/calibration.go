package lobby

import (
	"context"
	"database/sql"
	"encoding/json"

	"monopoly/internal/analysis"
)

// CalibrationData samples one pre-roll decision per match at a fixed round.
// The query does not sample at a fraction of the final length (lookahead).
func CalibrationData(ctx context.Context, db *sql.DB, mode string, round, limit int, cfg analysis.Config) ([]analysis.Observation, int, error) {
	rows, err := db.QueryContext(ctx, `SELECT b.frame,x.frame,g.state->'winningTeams'
 FROM rooms r JOIN games g ON g.room_id=r.id
 JOIN replay_frames b ON b.room_id=r.id AND b.version=1
 JOIN LATERAL (SELECT frame FROM replay_frames WHERE room_id=r.id
 AND frame->>'phase'='roll' AND (frame->>'round')::int=$2 ORDER BY version LIMIT 1) x ON true
 WHERE r.status='finished' AND g.state->>'modeId'=$1
 AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(g.state->'players') p WHERE p->>'name' ~* '^demo[0-9]+$' OR p->>'botModel' IS NOT NULL)
 ORDER BY r.created_at,r.id LIMIT $3`, mode, round, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var data []analysis.Observation
	skipped := 0
	for rows.Next() {
		var first, raw, final []byte
		if err := rows.Scan(&first, &raw, &final); err != nil {
			return nil, 0, err
		}
		var winners []int
		g, at, err := restoreFrame(first, raw)
		if err != nil || json.Unmarshal(final, &winners) != nil || len(winners) == 0 {
			skipped++
			continue
		}
		f, err := cfg.Public(ctx, g, at)
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		if err != nil || f.Completed*10 < cfg.Runs*9 {
			skipped++
			continue
		}
		data = append(data, analysis.Observe(g, f, winners))
	}
	return data, skipped, rows.Err()
}
