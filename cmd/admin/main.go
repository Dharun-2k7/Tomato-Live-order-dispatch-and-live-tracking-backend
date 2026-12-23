// Run locally against a migrated database. No HTTP route grants admin access.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"
)

func main() {
	if len(os.Args) != 2 || os.Getenv("DATABASE_URL") == "" {
		log.Fatal("Set DATABASE_URL and run go run ./cmd/admin email@example.com")
	}
	fmt.Print("New admin password (hidden): ")
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		log.Fatal("A terminal is required")
	}
	creds := auth.Credentials{Email: os.Args[1], Password: string(password)}
	clear(password)
	if !creds.Valid() {
		log.Fatal("Use a valid email and 8-72 password bytes")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("Invalid database settings")
	}
	defer pool.Close()
	user, err := auth.CreateAccount(ctx, pool, auth.Registration{Credentials: creds, Role: "admin"})
	if err != nil {
		log.Fatal("Creation failed. Check migrations, connectivity and email uniqueness.")
	}
	fmt.Println("Created admin", user.ID)
}
