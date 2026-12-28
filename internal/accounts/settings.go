package accounts

import (
	"bytes"
	"database/sql"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strconv"

	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
	"monopoly/internal/httpx"
)

func (a *API) signed(handler func(http.ResponseWriter, *http.Request, int64) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uid, err := a.SessionID(r)
		if err != nil {
			internal(w, err)
			return
		}
		if uid == 0 {
			fail(w, 401, "unauthorized", "Войдите в аккаунт.")
			return
		}
		if err = handler(w, r, uid); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fail(w, 404, "not_found", "Игрок не найден.")
				return
			}
			internal(w, err)
		}
	}
}

func (a *API) media(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var data []byte
	err = a.db.QueryRowContext(r.Context(), "SELECT data FROM profile_media WHERE user_id=$1 AND kind=$2", id, r.PathValue("kind")).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Write(data)
}

func (a *API) upload(w http.ResponseWriter, r *http.Request, uid int64) error {
	kind := r.PathValue("kind")
	if kind != "avatar" && kind != "cover" {
		fail(w, 400, "kind", "Неизвестный тип изображения.")
		return nil
	}
	if r.Method == "DELETE" {
		if _, err := a.db.ExecContext(r.Context(), "DELETE FROM profile_media WHERE user_id=$1 AND kind=$2", uid, kind); err != nil {
			return err
		}
	} else {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if err != nil {
			fail(w, 413, "size", "Максимальный размер — 4 МБ.")
			return nil
		}
		clean, err := cleanImage(data)
		if err != nil {
			fail(w, 400, "image", "Нужен JPEG или PNG до 8 мегапикселей.")
			return nil
		}
		if _, err = a.db.ExecContext(r.Context(), `INSERT INTO profile_media(user_id,kind,data) VALUES($1,$2,$3)
  ON CONFLICT(user_id,kind) DO UPDATE SET data=excluded.data,revision=DEFAULT`, uid, kind, clean); err != nil {
			return err
		}
	}
	w.WriteHeader(204)
	return nil
}

// Re-encode both uploads and imported pictures without metadata.
func cleanImage(data []byte) ([]byte, error) {
	return encodeCleanImage(data, 88)
}

func encodeCleanImage(data []byte, quality int) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 8_000_000 {
		return nil, errors.New("invalid image dimensions or format")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var clean bytes.Buffer
	if err = jpeg.Encode(&clean, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return clean.Bytes(), nil
}

func (a *API) security(w http.ResponseWriter, r *http.Request, uid int64) error {
	var req struct{ CurrentPassword, Password, PasswordRetype, Email string }
	if !decode(w, r, &req) {
		return nil
	}
	var email string
	var old []byte
	ctx := r.Context()
	if err := a.db.QueryRowContext(ctx, "SELECT coalesce(email,''),password_hash FROM accounts WHERE id=$1", uid).Scan(&email, &old); err != nil {
		return err
	}
	if old != nil && bcrypt.CompareHashAndPassword(old, passwordInput(req.CurrentPassword)) != nil {
		fail(w, 403, "password", "Неправильный текущий пароль.")
		return nil
	}
	var hash []byte
	changePassword := req.Password != "" || req.PasswordRetype != ""
	previousEmail := email
	if changePassword {
		if req.Email != "" || email == "" {
			fail(w, 400, "email", "Сначала сохраните почту отдельно от пароля.")
			return nil
		}
		if !validPassword(req.Password, req.PasswordRetype) {
			fail(w, 400, "password", "Пароли должны совпадать и содержать 4–32 символа.")
			return nil
		}
		var err error
		if hash, err = hashPassword(req.Password); err != nil {
			return err
		}
	} else if req.Email == "" {
		fail(w, 400, "empty", "Укажите новый пароль или адрес.")
		return nil
	}
	if req.Email != "" {
		email = normalize(req.Email)
		if !validEmail(email) {
			fail(w, 400, "email", "Некорректная электронная почта.")
			return nil
		}
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM password_resets WHERE user_id=$1", uid); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE accounts SET password_hash=coalesce(nullif($1::bytea,''::bytea),password_hash),email=$2
 WHERE id=$3 AND password_hash IS NOT DISTINCT FROM nullif($4::bytea,''::bytea)
 AND EXISTS(SELECT 1 FROM account_sessions WHERE digest=$5 AND user_id=$3 AND expires_at>now())
 AND coalesce(email,'')=$6`, hash, email, uid, old, sessionDigest(r), previousEmail)
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Code == "23505" {
		fail(w, 409, "email", "Почта уже занята.")
		return nil
	}
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		fail(w, 409, "conflict", "Войдите в аккаунт повторно.")
		return nil
	}
	if changePassword {
		if _, err = tx.ExecContext(ctx, "DELETE FROM account_sessions WHERE user_id=$1 AND digest<>$2", uid, sessionDigest(r)); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	httpx.JSON(w, 200, map[string]string{"email": email})
	return nil
}

func (a *API) revokeOthers(w http.ResponseWriter, r *http.Request, uid int64) error {
	result, err := a.db.ExecContext(r.Context(), `DELETE FROM account_sessions WHERE user_id=$1 AND digest<>$2
 AND EXISTS(SELECT FROM account_sessions WHERE user_id=$1 AND digest=$2 AND expires_at>now())`, uid, sessionDigest(r))
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	httpx.JSON(w, 200, map[string]int64{"revoked": n})
	return nil
}
