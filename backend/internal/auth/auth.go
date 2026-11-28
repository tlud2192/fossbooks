// Package auth implements the compact, HMAC-signed session tokens used by the
// API. No third-party JWT dependency is needed: the payload is signed with the
// configured secret and verified on every request.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const DefaultTTL = 12 * time.Hour

type Claims struct {
	UserID    int64  `json:"uid"`
	Username  string `json:"usr"`
	Role      string `json:"rol"`
	Version   int32  `json:"ver"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

type Principal struct {
	ID       int64
	Username string
	Role     string
	Version  int32
}

func Issue(secret string, p Principal, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	now := time.Now()
	claims := Claims{
		UserID:    p.ID,
		Username:  p.Username,
		Role:      p.Role,
		Version:   p.Version,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(ttl).Unix(),
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(body)
	return encoded + "." + sign(secret, encoded), nil
}

func Verify(secret, token string) (Principal, error) {
	parts := splitToken(token)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return Principal{}, errors.New("invalid token")
	}
	if !hmac.Equal([]byte(sign(secret, parts[0])), []byte(parts[1])) {
		return Principal{}, errors.New("invalid token signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Principal{}, errors.New("invalid token payload")
	}
	var claims Claims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return Principal{}, errors.New("invalid token payload")
	}
	if claims.ExpiresAt <= time.Now().Unix() {
		return Principal{}, errors.New("token expired")
	}
	if claims.UserID <= 0 || claims.Username == "" {
		return Principal{}, errors.New("incomplete token")
	}
	return Principal{
		ID:       claims.UserID,
		Username: claims.Username,
		Role:     claims.Role,
		Version:  claims.Version,
	}, nil
}

func sign(secret, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprint(mac, payload)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func splitToken(token string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(token); i++ {
		if token[i] == '.' {
			parts = append(parts, token[start:i])
			start = i + 1
		}
	}
	return append(parts, token[start:])
}
