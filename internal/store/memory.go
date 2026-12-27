package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

var (
	ErrExists   = errors.New("user already exists")
	ErrNotFound = errors.New("not found")
)

type User struct {
	ID           string
	Username     string
	PasswordHash []byte
}

type refreshRec struct {
	UserID  string
	Expires time.Time
}

type Store struct {
	mu      sync.RWMutex
	byName  map[string]*User
	byID    map[string]*User
	refresh map[string]refreshRec
}

func New() *Store {
	return &Store{
		byName:  map[string]*User{},
		byID:    map[string]*User{},
		refresh: map[string]refreshRec{},
	}
}

func NewID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Store) CreateUser(username string, hash []byte) (*User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.byName[username]; ok {
		return nil, ErrExists
	}
	u := &User{ID: NewID(), Username: username, PasswordHash: hash}
	s.byName[username] = u
	s.byID[u.ID] = u
	return u, nil
}

func (s *Store) UserByName(name string) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if u, ok := s.byName[name]; ok {
		return u, nil
	}
	return nil, ErrNotFound
}

func (s *Store) UserByID(id string) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if u, ok := s.byID[id]; ok {
		return u, nil
	}
	return nil, ErrNotFound
}

func (s *Store) SaveRefresh(jti, userID string, exp time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh[jti] = refreshRec{userID, exp}
}

// ConsumeRefresh атомарно удаляет jti и сообщает, был ли он валиден.
func (s *Store) ConsumeRefresh(jti, userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.refresh[jti]
	if !ok {
		return false
	}
	delete(s.refresh, jti)
	return rec.UserID == userID && time.Now().Before(rec.Expires)
}

func (s *Store) RevokeAllRefresh(userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.refresh {
		if v.UserID == userID {
			delete(s.refresh, k)
		}
	}
}
