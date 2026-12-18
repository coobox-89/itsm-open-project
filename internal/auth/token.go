package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// claims of the session token (a compact HS256 JWT).
type claims struct {
	Sub string `json:"sub"`
	Tid string `json:"tid"`
	Aud string `json:"aud"`
	Iat int64  `json:"iat"`
	Ims int64  `json:"ims"` // issue time in milliseconds, for revocation
	Exp int64  `json:"exp"`
}

const audience = "alveo"

var (
	jwtHeader     = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	errBadToken   = errors.New("invalid token")
	errExpiredJWT = errors.New("token expired")
)

func sign(key []byte, c claims) (string, error) {
	body, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	unsigned := jwtHeader + "." + base64.RawURLEncoding.EncodeToString(body)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func verify(key []byte, token string, now time.Time) (claims, error) {
	return verifyAud(key, token, now, audience)
}

func verifyAud(key []byte, token string, now time.Time, aud string) (claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != jwtHeader {
		return claims{}, errBadToken
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return claims{}, errBadToken
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claims{}, errBadToken
	}
	var c claims
	if err := json.Unmarshal(body, &c); err != nil || c.Aud != aud || c.Sub == "" || c.Tid == "" {
		return claims{}, errBadToken
	}
	if now.Unix() >= c.Exp {
		return claims{}, errExpiredJWT
	}
	return c, nil
}
