package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	issuer   = "tomato-live"
	audience = "tomato-api"
	lifetime = time.Hour
)

type Claims struct {
	Tour bool   `json:"tour,omitempty"`
	Role string `json:"role"`
	jwt.RegisteredClaims
}

func (c Claims) Validate() error {
	if uuid.Validate(c.Subject) != nil {
		return errors.New("invalid subject")
	}
	switch c.Role {
	case "customer", "restaurant", "rider", "admin":
		return nil
	default:
		return errors.New("invalid role")
	}
}

// Tokens holds the server-only signing key.
type Tokens struct {
	DemoEnabled bool
	Key         []byte
}

func (t Tokens) Issue(id, role string) (string, error) {
	return t.issue(id, role, false)
}
func (t Tokens) IssueTour(id, role string) (string, error) {
	if !t.DemoEnabled || role == "admin" {
		return "", errors.New("invalid demo role")
	}
	return t.issue(id, role, true)
}
func (t Tokens) issue(id, role string, tour bool) (string, error) {
	now := time.Now()
	ttl := lifetime
	if tour {
		ttl = 15 * time.Minute
	}
	claims := Claims{Tour: tour, Role: role, RegisteredClaims: jwt.RegisteredClaims{
		Subject: id, Issuer: issuer, Audience: jwt.ClaimStrings{audience},
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
	}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.Key)
}

func (t Tokens) Verify(raw string) (Claims, error) {
	var claims Claims
	_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) { return t.Key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer),
		jwt.WithAudience(audience), jwt.WithExpirationRequired())
	if err != nil {
		return Claims{}, err
	}
	if claims.Tour && !t.DemoEnabled {
		return Claims{}, errors.New("demo disabled")
	}
	return claims, nil
}
