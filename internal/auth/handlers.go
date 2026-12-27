package auth

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"monopoly/internal/httpx"
	"monopoly/internal/store"
)

type Handlers struct {
	M  *Manager
	St *store.Store
}

type credsReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type refreshReq struct {
	RefreshToken string `json:"refresh_token"`
}

func (h *Handlers) Register(w http.ResponseWriter, r *http.Request) {
	var req credsReq
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, 400, "bad json")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 3 || len(req.Username) > 32 || utf8.RuneCountInString(req.Password) < 4 || len(req.Password) > 72 {
		httpx.Error(w, 400, "username 3-32 chars, password 4+ chars, 72 bytes max")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		httpx.Error(w, 500, "internal error")
		return
	}
	u, err := h.St.CreateUser(req.Username, hash)
	if errors.Is(err, store.ErrExists) {
		httpx.Error(w, 409, "username taken")
		return
	} else if err != nil {
		httpx.Error(w, 500, "internal error")
		return
	}
	pair, err := h.M.Issue(u.ID)
	if err != nil {
		httpx.Error(w, 500, "internal error")
		return
	}
	httpx.JSON(w, 201, pair)
}

func (h *Handlers) Login(w http.ResponseWriter, r *http.Request) {
	var req credsReq
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, 400, "bad json")
		return
	}
	u, err := h.St.UserByName(strings.TrimSpace(req.Username))
	if err != nil || bcrypt.CompareHashAndPassword(u.PasswordHash, []byte(req.Password)) != nil {
		httpx.Error(w, 401, "invalid credentials")
		return
	}
	pair, err := h.M.Issue(u.ID)
	if err != nil {
		httpx.Error(w, 500, "internal error")
		return
	}
	httpx.JSON(w, 200, pair)
}

func (h *Handlers) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshReq
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, 400, "bad json")
		return
	}
	pair, err := h.M.Rotate(req.RefreshToken)
	if err != nil {
		httpx.Error(w, 401, "invalid refresh token")
		return
	}
	httpx.JSON(w, 200, pair)
}

func (h *Handlers) Logout(w http.ResponseWriter, r *http.Request) {
	var req refreshReq
	if err := httpx.Decode(r, &req); err == nil {
		h.M.Revoke(req.RefreshToken)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) Me(w http.ResponseWriter, r *http.Request) {
	u, err := h.St.UserByID(UserID(r.Context()))
	if err != nil {
		httpx.Error(w, 404, "user not found")
		return
	}
	httpx.JSON(w, 200, map[string]string{"id": u.ID, "username": u.Username})
}
