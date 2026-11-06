// Package auth handles password hashing, JWT session cookies and the request
// middleware that loads the current user.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"chessorbit/internal/model"
	"chessorbit/internal/store"
)

const (
	CookieName = "session"
	SessionTTL = 7 * 24 * time.Hour
)

// HashPassword bcrypts a password for storage.
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	return string(b), err
}

// CheckPassword verifies a password against a stored hash.
func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// NewOpaqueToken returns a random URL-safe token and the SHA-256 hash stored
// in the database. Emails only ever contain the raw token.
func NewOpaqueToken() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashOpaqueToken(raw), nil
}

func HashOpaqueToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// sessionClaims adds the session version so a password reset or ban can
// invalidate every previously issued cookie.
type sessionClaims struct {
	Version int `json:"v"`
	jwt.RegisteredClaims
}

// NewToken signs a JWT for the user id and session version.
func NewToken(secret, userID string, version int, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := sessionClaims{
		Version: version,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

// ParseToken validates a JWT and returns the user id and session version.
func ParseToken(secret, tokenStr string) (string, int, error) {
	tok, err := jwt.ParseWithClaims(tokenStr, &sessionClaims{},
		func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, errors.New("unexpected signing method")
			}
			return []byte(secret), nil
		},
		jwt.WithValidMethods([]string{"HS256"}))
	if err != nil || !tok.Valid {
		return "", 0, errors.New("invalid token")
	}
	claims, ok := tok.Claims.(*sessionClaims)
	if !ok || claims.Subject == "" {
		return "", 0, errors.New("invalid claims")
	}
	return claims.Subject, claims.Version, nil
}

// SetSessionCookie writes the httpOnly session cookie.
func SetSessionCookie(w http.ResponseWriter, token string, secure bool, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie expires the session cookie.
func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

type ctxKey int

const userKey ctxKey = 1

// UserFrom returns the authenticated user attached by Middleware.
func UserFrom(ctx context.Context) *model.User {
	u, _ := ctx.Value(userKey).(*model.User)
	return u
}

// WithUser attaches a user (used by tests).
func WithUser(ctx context.Context, u *model.User) context.Context {
	return context.WithValue(ctx, userKey, u)
}

// Middleware authenticates requests via the session cookie.
type Middleware struct {
	Store  *store.Store
	Secret string
}

// Require accepts only a valid, non-banned session.
func (m *Middleware) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := m.user(r)
		if !ok {
			unauthorized(w)
			return
		}
		_ = m.Store.TouchLastSeen(r.Context(), u.ID)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
	})
}

// Optional attaches the user when a valid cookie is present and otherwise
// continues anonymously. It is used by public endpoints (analytics events,
// feedback) that still want to attribute activity to an account.
func (m *Middleware) Optional(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, ok := m.user(r); ok {
			_ = m.Store.TouchLastSeen(r.Context(), u.ID)
			r = r.WithContext(context.WithValue(r.Context(), userKey, u))
		}
		next.ServeHTTP(w, r)
	})
}

// Admin wraps Require and rejects non-admin accounts.
func (m *Middleware) Admin(next http.Handler) http.Handler {
	return m.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := UserFrom(r.Context())
		if u == nil || !u.IsAdmin {
			writeJSONError(w, http.StatusForbidden, "admin access required")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

func (m *Middleware) user(r *http.Request) (*model.User, bool) {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return nil, false
	}
	uid, version, err := ParseToken(m.Secret, c.Value)
	if err != nil {
		return nil, false
	}
	u, err := m.Store.GetUserByID(r.Context(), uid)
	if err != nil || u == nil {
		return nil, false
	}
	if u.SessionVersion != version || u.Banned {
		return nil, false
	}
	return u, true
}

func unauthorized(w http.ResponseWriter) {
	writeJSONError(w, http.StatusUnauthorized, "unauthorized")
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":"` + msg + `"}`))
}
