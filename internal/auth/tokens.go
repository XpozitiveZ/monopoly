package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"monopoly/internal/config"
	"monopoly/internal/store"
)

const (
	TypeAccess  = "access"
	TypeRefresh = "refresh"
)

type Claims struct {
	Type string `json:"typ"`
	jwt.RegisteredClaims
}

type Pair struct {
	AccessToken      string    `json:"access_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

type Manager struct {
	cfg   config.Config
	store *store.Store
}

func NewManager(cfg config.Config, st *store.Store) *Manager {
	return &Manager{cfg: cfg, store: st}
}

func (m *Manager) sign(typ, userID, jti string, ttl time.Duration, secret []byte) (string, time.Time, error) {
	now := time.Now()
	exp := now.Add(ttl)
	c := Claims{
		Type: typ,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "monopoly",
		},
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(secret)
	return s, exp, err
}

func (m *Manager) Issue(userID string) (Pair, error) {
	at, aexp, err := m.sign(TypeAccess, userID, store.NewID(), m.cfg.AccessTTL, m.cfg.AccessSecret)
	if err != nil {
		return Pair{}, err
	}
	jti := store.NewID()
	rt, rexp, err := m.sign(TypeRefresh, userID, jti, m.cfg.RefreshTTL, m.cfg.RefreshSecret)
	if err != nil {
		return Pair{}, err
	}
	m.store.SaveRefresh(jti, userID, rexp)
	return Pair{at, aexp, rt, rexp}, nil
}

func (m *Manager) parse(token, typ string, secret []byte) (*Claims, error) {
	c := &Claims{}
	_, err := jwt.ParseWithClaims(token, c, func(*jwt.Token) (any, error) {
		return secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("monopoly"), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	if c.Type != typ || c.Subject == "" {
		return nil, errors.New("wrong token type")
	}
	return c, nil
}

func (m *Manager) ParseAccess(t string) (*Claims, error) {
	return m.parse(t, TypeAccess, m.cfg.AccessSecret)
}

func (m *Manager) ParseRefresh(t string) (*Claims, error) {
	return m.parse(t, TypeRefresh, m.cfg.RefreshSecret)
}

// Rotate проверяет refresh, гасит его и выдаёт новую пару.
// Повторное использование уже погашенного токена => отзываем все сессии пользователя.
func (m *Manager) Rotate(refresh string) (Pair, error) {
	c, err := m.ParseRefresh(refresh)
	if err != nil {
		return Pair{}, err
	}
	if !m.store.ConsumeRefresh(c.ID, c.Subject) {
		m.store.RevokeAllRefresh(c.Subject)
		return Pair{}, errors.New("refresh token reused or revoked")
	}
	return m.Issue(c.Subject)
}

func (m *Manager) Revoke(refresh string) {
	if c, err := m.ParseRefresh(refresh); err == nil {
		m.store.ConsumeRefresh(c.ID, c.Subject)
	}
}
