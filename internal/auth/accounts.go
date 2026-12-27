package auth

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID    string  `json:"id"`
	Role  string  `json:"role"`
	Email *string `json:"email,omitempty"`
}

type Point struct {
	Lat *float64 `json:"lat"`
	Lng *float64 `json:"lng"`
}

func (p *Point) Valid() bool {
	return p != nil && p.Lat != nil && p.Lng != nil && *p.Lat >= -90 && *p.Lat <= 90 && *p.Lng >= -180 && *p.Lng <= 180
}

type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (c *Credentials) Valid() bool {
	c.Email = strings.ToLower(strings.TrimSpace(c.Email))
	addr, err := mail.ParseAddress(c.Email)
	return err == nil && addr.Address == c.Email && len(c.Email) <= 254 &&
		len(c.Password) >= 8 && len(c.Password) <= 72
}

const Practice = "00000000-0000-4000-8000-000000000001"

type Registration struct {
	Workspace *string `json:"-"`
	Credentials
	Role   string `json:"role"`
	Pickup *Point `json:"pickup"`
}

func (r *Registration) Valid() bool {
	if !r.Credentials.Valid() {
		return false
	}
	switch r.Role {
	case "customer", "rider":
		return r.Pickup == nil
	case "restaurant":
		return r.Pickup.Valid()
	default:
		return false
	}
}

// CreateAccount is also used by the trusted, local admin command.
func CreateAccount(ctx context.Context, pool *pgxpool.Pool, r Registration) (User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(r.Password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	user := User{Role: r.Role, Email: &r.Email}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, "INSERT INTO users(email,password_hash,role,workspace) VALUES ($1,$2,$3,$4) RETURNING id",
			r.Email, string(hash), r.Role, r.Workspace).Scan(&user.ID)
		if err != nil {
			return err
		}
		switch r.Role {
		case "restaurant":
			_, err = tx.Exec(ctx, "INSERT INTO restaurants(id,pickup) VALUES($1,ST_Point($2,$3,4326)::geography)", user.ID, *r.Pickup.Lng, *r.Pickup.Lat)
		case "rider":
			_, err = tx.Exec(ctx, "INSERT INTO riders(id) VALUES ($1)", user.ID)
		}
		return err
	})
	return user, err
}

var ErrCredentials = errors.New("invalid credentials")

func Login(ctx context.Context, pool *pgxpool.Pool, c Credentials) (User, error) {
	user := User{Email: &c.Email}
	var hash string
	err := pool.QueryRow(ctx, "SELECT id,role,password_hash FROM users WHERE email=$1", c.Email).Scan(&user.ID, &user.Role, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		// Spend the same bcrypt cost even when the email is unknown.
		_, _ = bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
		return User{}, ErrCredentials
	}
	if err != nil {
		return User{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(c.Password)) != nil {
		return User{}, ErrCredentials
	}
	return user, nil
}
