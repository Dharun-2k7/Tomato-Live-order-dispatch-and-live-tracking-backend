package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestToken(t *testing.T) {
	tokens := Tokens{Key: []byte("test-key-only-0123456789abcdef0123456789abcdef")}
	id := uuid.NewString()
	raw, err := tokens.Issue(id, "admin")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := tokens.Verify(raw)
	if err != nil || claims.Subject != id || claims.Role != "admin" {
		t.Fatal("invalid round trip", err)
	}
	other := Tokens{Key: []byte("different-test-key-0123456789abcdef")}
	if _, err := other.Verify(raw); err == nil {
		t.Fatal("accepted wrong signature")
	}
	for name, change := range map[string]func(*Claims){
		"expired":       func(c *Claims) { c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute)) },
		"no expiration": func(c *Claims) { c.ExpiresAt = nil },
		"issuer":        func(c *Claims) { c.Issuer = "other" },
		"audience":      func(c *Claims) { c.Audience = nil },
		"subject":       func(c *Claims) { c.Subject = "bad" },
		"role":          func(c *Claims) { c.Role = "other" },
		"algorithm":     func(c *Claims) {},
	} {
		t.Run(name, func(t *testing.T) {
			bad := claims
			change(&bad)
			method := jwt.SigningMethodHS256
			if name == "algorithm" {
				method = jwt.SigningMethodHS512
			}
			signed, err := jwt.NewWithClaims(method, bad).SignedString(tokens.Key)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tokens.Verify(signed); err == nil {
				t.Fatal("accepted invalid token")
			}
		})
	}
}
