package orders

import (
	"context"
	"errors"
	"strings"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/jackc/pgx/v5"
)

type Dish struct {
	Description string `json:"description,omitempty"`
	Veg         *bool  `json:"veg,omitempty"`
	Name        string `json:"name"`
	Price       int64  `json:"price"`
	Image       string `json:"img"`
	Category    string `json:"category"`
	Cuisine     string `json:"cuisine"`
}

type Menu struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	Accepting bool   `json:"accepting"`
	Dishes    []Dish `json:"menu"`
}

func cleanText(value *string, max int) bool {
	*value = strings.TrimSpace(*value)
	return *value != "" && len(*value) <= max && !strings.ContainsRune(*value, 0)
}

func (m *Menu) Valid() bool {
	if !cleanText(&m.Name, 80) || !cleanText(&m.Address, 240) || len(m.Dishes) < 1 || len(m.Dishes) > 20 {
		return false
	}
	seen := make(map[string]bool)
	for i := range m.Dishes {
		d := &m.Dishes[i]
		if (d.Description != "" && !cleanText(&d.Description, 200)) || !cleanText(&d.Name, 80) || !cleanText(&d.Category, 40) || !cleanText(&d.Cuisine, 40) ||
			d.Price < 1 || d.Price > 10000000 || seen[strings.ToLower(d.Name)] {
			return false
		}
		seen[strings.ToLower(d.Name)] = true
		// Only local food artwork can appear on the public storefront.
		switch d.Image {
		case "biryani", "burger", "pizza", "dosa", "momos", "pasta", "coffee", "salad", "dessert", "bowl", "sushi", "idli", "parotta", "chinese", "north", "south", "juice", "icecream", "fries", "shawarma":
		default:
			return false
		}
	}
	return true
}

var ErrMenu = errors.New("menu unavailable or order changed")

// Authorize and lock the restaurant before pricing a new order. Older storefront
// customers have password logins in the shared practice workspace. They can also
// buy from public menus. Private tours and evaluator actors stay in their pool.
func (in CreateInput) checkMenu(ctx context.Context, tx pgx.Tx, customer string) error {
	var dishes []Dish
	var open bool
	err := tx.QueryRow(ctx, `
    SELECT r.menu,r.accepting FROM restaurants r JOIN users owner ON owner.id=r.id
    JOIN users buyer ON buyer.id=$2
    WHERE r.id=$1 AND (
      (owner.workspace IS NOT DISTINCT FROM buyer.workspace
       AND owner.dispatch_pool IS NOT DISTINCT FROM buyer.dispatch_pool)
      OR (buyer.workspace=$3 AND buyer.email IS NOT NULL
          AND owner.workspace IS NULL AND owner.email IS NOT NULL AND r.menu IS NOT NULL)
    )
    FOR SHARE OF r,owner,buyer`, in.RestaurantID, customer, auth.Practice).Scan(&dishes, &open)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRestaurant
	}
	if err != nil {
		return err
	}
	// Existing evaluator and API-only restaurants have no published price list.
	if dishes == nil && in.Address == "" {
		return nil
	}
	if !open || in.Address == "" || len(in.Items) == 0 {
		return ErrMenu
	}
	prices := make(map[string]int64, len(dishes))
	for _, d := range dishes {
		prices[d.Name] = d.Price
	}
	var total int64
	for _, line := range in.Items {
		price, ok := prices[line.Name]
		if !ok {
			return ErrMenu
		}
		delete(prices, line.Name)
		total += price * int64(line.Quantity)
	}
	if total != in.Total {
		return ErrMenu
	}
	return nil
}
