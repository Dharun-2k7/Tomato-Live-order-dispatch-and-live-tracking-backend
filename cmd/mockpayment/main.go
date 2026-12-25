// Command mockpayment signs a local test event and prints JSON. It sends nothing.
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
)

func main() {
	order := flag.String("order", "", "order UUID")
	amount := flag.Int64("amount", 0, "positive amount in minor units")
	event := flag.String("event", "evt_"+uuid.NewString(), "provider event ID")
	timestamp := flag.Int64("timestamp", time.Now().Unix(), "Unix seconds")
	flag.Parse()
	secret := os.Getenv("PAYMENT_WEBHOOK_SECRET")
	if secret == "" {
		log.Fatal("PAYMENT_WEBHOOK_SECRET is required")
	}
	if len(*order) != 36 || uuid.Validate(*order) != nil || *amount <= 0 || *event == "" {
		log.Fatal("usage: go run ./cmd/mockpayment -order <uuid> -amount <minor units>")
	}
	body, err := json.Marshal(map[string]any{
		"id": *event, "type": "payment.succeeded",
		"data": map[string]any{"order_id": *order, "amount": *amount},
	})
	if err != nil {
		log.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", *timestamp, body)
	signature := fmt.Sprintf("t=%d,v1=%x", *timestamp, mac.Sum(nil))
	if err := json.NewEncoder(os.Stdout).Encode(map[string]string{"body": string(body), "signature": signature}); err != nil {
		log.Fatal(err)
	}
}
