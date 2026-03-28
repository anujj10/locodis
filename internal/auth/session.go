package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"locodis/internal/domain"
)

var ErrInvalidSession = errors.New("invalid session token")

type SessionClaims struct {
	RoomID    string              `json:"room_id"`
	ClientID  string              `json:"client_id"`
	MemberID  string              `json:"member_id"`
	Role      domain.MemberRole   `json:"role"`
	Status    domain.MemberStatus `json:"status"`
	ExpiresAt time.Time           `json:"expires_at"`
}

type SessionManager struct {
	key []byte
}

func NewSessionManager() *SessionManager {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return &SessionManager{key: key}
}

func (m *SessionManager) Issue(claims SessionClaims, ttl time.Duration) (string, error) {
	claims.ExpiresAt = time.Now().Add(ttl).UTC()
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	sig := m.sign(payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func (m *SessionManager) Verify(token string) (SessionClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return SessionClaims{}, ErrInvalidSession
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return SessionClaims{}, ErrInvalidSession
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return SessionClaims{}, ErrInvalidSession
	}
	if !hmac.Equal(sig, m.sign(payload)) {
		return SessionClaims{}, ErrInvalidSession
	}
	var claims SessionClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return SessionClaims{}, ErrInvalidSession
	}
	if time.Now().After(claims.ExpiresAt) {
		return SessionClaims{}, ErrInvalidSession
	}
	return claims, nil
}

func (m *SessionManager) sign(payload []byte) []byte {
	mac := hmac.New(sha256.New, m.key)
	mac.Write(payload)
	return mac.Sum(nil)
}
