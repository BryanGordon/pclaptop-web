package catalog

import (
	"reflect"
	"testing"
	"time"
)

// TestNewProductBuildsTheEntity pins the request-to-entity mapping: every field
// the client sends survives, and the creation date comes from the caller's clock
// rather than from the body.
func TestNewProductBuildsTheEntity(t *testing.T) {
	createdAt := time.Date(2026, 12, 3, 10, 30, 0, 0, time.UTC)
	input := NewProduct{
		Slug:     "asus-tuf-a15",
		Model:    "Asus TUF A15",
		Category: "equipos",
		Price:    Price{Amount: 1450, Currency: "USD"},
		Specs:    []string{"AMD Ryzen 7 7435HS"},
		Image:    NewImage{URL: "/media/pcs/tuf.webp", Alt: "Laptop Asus TUF A15"},
		Tags:     &Tags{Brand: "asus", Storage: []string{"512gb"}},
		OnOffer:  true,
	}

	want := Product{
		Slug:      "asus-tuf-a15",
		Model:     "Asus TUF A15",
		Category:  "equipos",
		Price:     Price{Amount: 1450, Currency: "USD"},
		Specs:     []string{"AMD Ryzen 7 7435HS"},
		Image:     Image{URL: "/media/pcs/tuf.webp", Alt: "Laptop Asus TUF A15"},
		Tags:      &Tags{Brand: "asus", Storage: []string{"512gb"}},
		CreatedAt: createdAt,
		OnOffer:   true,
	}

	if got := input.Product(createdAt); !reflect.DeepEqual(got, want) {
		t.Fatalf("Product(createdAt) = %+v, want %+v", got, want)
	}
}
