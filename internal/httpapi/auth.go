package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"sync"
	"time"

	"promtok/internal/domain"
)

// sessionCookie — имя Cookie, в которой хранится токен сессии.
const sessionCookie = "promtok_session"

// sessionTTL — срок жизни сессии.
const sessionTTL = 12 * time.Hour

// session — данные сессии авторизации.
type session struct {
	login   string
	expires time.Time
}

// sessionStore — in-memory хранилище активных сессий.
type sessionStore struct {
	mu       sync.Mutex
	sessions map[string]session
	secret   string
}

// userContextKey — ключ контекста для пользователя запроса.
type userContextKey struct{}

// newSessionStore создаёт хранилище сессий, защищённое секретом.
func newSessionStore(secret string) *sessionStore {
	return &sessionStore{
		sessions: make(map[string]session),
		secret:   secret,
	}
}

// create создаёт новую сессию для пользователя и возвращает токен.
func (s *sessionStore) create(login string) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[token] = session{login: login, expires: time.Now().Add(sessionTTL)}
	return token, nil
}

// get возвращает сессию по токену, если она существует и не истекла.
func (s *sessionStore) get(token string) (session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[token]
	if !ok || time.Now().After(sess.expires) {
		delete(s.sessions, token)
		return session{}, false
	}
	return sess, true
}

// destroy удаляет сессию (выход из системы).
func (s *sessionStore) destroy(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, token)
}

// sessionToken возвращает токен сессии текущего пользователя из запроса.
func sessionToken(r *http.Request) string {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		return cookie.Value
	}
	return ""
}

// randomToken генерирует случайный токен сессии.
func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// withUser помещает пользователя в контекст запроса.
func withUser(ctx context.Context, user *domain.User) context.Context {
	return context.WithValue(ctx, userContextKey{}, user)
}

// setSessionCookie устанавливает Cookie с токеном сессии.
func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
}

// clearSessionCookie удаляет Cookie сессии.
func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}
