//go:build demo

package accounts

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
)

// Only built for the local demo fixture, never linked into the API.
func DemoAccount(ctx context.Context, tx *sql.Tx, number int) error {
	nick := fmt.Sprintf("demo%d", number)
	hash, err := hashPassword("demo")
	if err != nil {
		return err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO accounts(nick,nick_key,email,password_hash) VALUES($1,$1,$2,$3)
 ON CONFLICT(email) DO UPDATE SET password_hash=EXCLUDED.password_hash WHERE accounts.nick_key=EXCLUDED.nick_key RETURNING id`, nick, nick+"@example.com", hash).Scan(&id)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM account_sessions WHERE user_id=$1", id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM password_resets WHERE user_id=$1", id); err != nil {
		return err
	}
	palette := []color.RGBA{{222, 74, 89, 255}, {53, 156, 215, 255}, {84, 175, 124, 255}, {141, 104, 214, 255}}
	dots := [][]image.Point{{{80, 80}}, {{53, 53}, {107, 107}}, {{45, 45}, {80, 80}, {115, 115}}, {{53, 53}, {107, 107}, {53, 107}, {107, 53}}}
	img := image.NewRGBA(image.Rect(0, 0, 160, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 160; x++ {
			c := palette[number-1]
			for _, p := range dots[number-1] {
				if (p.X-x)*(p.X-x)+(p.Y-y)*(p.Y-y) < 14*14 {
					c = color.RGBA{255, 255, 255, 255}
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var data bytes.Buffer
	if err = jpeg.Encode(&data, img, nil); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO profile_media(user_id,kind,data) VALUES($1,'avatar',$2) ON CONFLICT DO NOTHING", id, data.Bytes())
	return err
}
