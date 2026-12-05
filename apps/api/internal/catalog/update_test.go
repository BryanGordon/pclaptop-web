package catalog

import (
	"reflect"
	"testing"
	"time"
)

func baseProduct() Product {
	return Product{
		Slug:       "asus-tuf-a15",
		Model:      "Asus TUF A15",
		Category:   "equipos",
		Price:      Price{Amount: 1450, Currency: "USD"},
		Specs:      []string{"AMD Ryzen 7 7435HS"},
		Image:      Image{URL: "/media/pcs/tuf.webp", Alt: "Laptop Asus TUF A15", Width: ptrInt(800), Height: ptrInt(600)},
		Tags:       &Tags{Brand: "asus"},
		CreatedAt:  time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		OnOffer:    true,
		OfferPrice: &Price{Amount: 1200, Currency: "USD"},
	}
}

func ptrInt(value int) *int { return &value }

func ptrString(value string) *string { return &value }

func ptrBool(value bool) *bool { return &value }

// TestUpdateProductAppliesOnlyThePresentFields pins the partial contract: an
// absent field keeps its stored value, a present one replaces it, and the slug,
// the creation date and the price currency are never touched.
func TestUpdateProductAppliesOnlyThePresentFields(t *testing.T) {
	original := baseProduct()

	updated := UpdateProduct{
		Model:   ptrString("Asus TUF A15 (2026)"),
		Price:   &PriceUpdate{Amount: 1399},
		Specs:   &[]string{"Ryzen 7", "16GB"},
		OnOffer: ptrBool(false),
	}.ApplyTo(original)

	if updated.Model != "Asus TUF A15 (2026)" {
		t.Fatalf("model was not applied: %q", updated.Model)
	}
	if updated.Price.Amount != 1399 {
		t.Fatalf("amount was not applied: %v", updated.Price.Amount)
	}
	if updated.Price.Currency != "USD" {
		t.Fatalf("the currency must never change, got %q", updated.Price.Currency)
	}
	if !reflect.DeepEqual(updated.Specs, []string{"Ryzen 7", "16GB"}) {
		t.Fatalf("specs were not applied: %v", updated.Specs)
	}
	if updated.OnOffer {
		t.Fatal("onOffer: false must clear the flag")
	}

	// The fields the update did not carry keep their stored value.
	if updated.Slug != original.Slug || !updated.CreatedAt.Equal(original.CreatedAt) {
		t.Fatalf("the identity fields changed: %+v", updated)
	}
	if updated.Category != original.Category {
		t.Fatalf("category changed without being sent: %q", updated.Category)
	}
	if updated.Tags == nil || updated.Tags.Brand != "asus" {
		t.Fatalf("tags changed without being sent: %+v", updated.Tags)
	}
	if updated.OfferPrice == nil || updated.OfferPrice.Amount != 1200 {
		t.Fatalf("offerPrice changed without being sent: %+v", updated.OfferPrice)
	}
	if updated.Image.URL != original.Image.URL || updated.Image.Alt != original.Image.Alt {
		t.Fatalf("image changed without being sent: %+v", updated.Image)
	}
}

// TestUpdateProductImageKeepsDimensionsOnlyForTheSameURL pins the one piece of
// server metadata a client can indirectly invalidate: dimensions describe a
// file, so a new URL resets them and a new alt text keeps them.
func TestUpdateProductImageKeepsDimensionsOnlyForTheSameURL(t *testing.T) {
	original := baseProduct()

	sameURL := UpdateProduct{Image: &NewImage{URL: original.Image.URL, Alt: "New alt"}}.ApplyTo(original)
	if sameURL.Image.Alt != "New alt" {
		t.Fatalf("the alt text was not applied: %q", sameURL.Image.Alt)
	}
	if sameURL.Image.Width == nil || *sameURL.Image.Width != 800 || sameURL.Image.Height == nil || *sameURL.Image.Height != 600 {
		t.Fatalf("the same URL must keep the dimensions: %+v", sameURL.Image)
	}

	newURL := UpdateProduct{Image: &NewImage{URL: "/media/pcs/tuf-2026.webp", Alt: "New alt"}}.ApplyTo(original)
	if newURL.Image.Width != nil || newURL.Image.Height != nil {
		t.Fatalf("a new URL must reset the dimensions: %+v", newURL.Image)
	}
	if newURL.Image.URL != "/media/pcs/tuf-2026.webp" {
		t.Fatalf("the new URL was not applied: %q", newURL.Image.URL)
	}
}

func TestUpdateProductClearsOptionalObjects(t *testing.T) {
	original := baseProduct()

	cleared := UpdateProduct{ClearTags: true, ClearOfferPrice: true}.ApplyTo(original)
	if cleared.Tags != nil {
		t.Fatalf("tags were not cleared: %+v", cleared.Tags)
	}
	if cleared.OfferPrice != nil {
		t.Fatalf("offerPrice was not cleared: %+v", cleared.OfferPrice)
	}

	// A present object replaces the stored one, null or not.
	replaced := UpdateProduct{Tags: &Tags{Brand: "hp"}, OfferPrice: &Price{Amount: 1000, Currency: "EUR"}}.ApplyTo(original)
	if replaced.Tags == nil || replaced.Tags.Brand != "hp" {
		t.Fatalf("tags were not replaced: %+v", replaced.Tags)
	}
	if replaced.OfferPrice == nil || replaced.OfferPrice.Currency != "EUR" {
		t.Fatalf("offerPrice was not replaced: %+v", replaced.OfferPrice)
	}
}

func TestUpdateCategoryAppliesOnlyThePresentFields(t *testing.T) {
	original := Category{
		Slug:        "monitores",
		Label:       "Monitores",
		Description: "Pantallas.",
		Image:       &Image{URL: "/media/monitores.webp", Alt: "Monitores"},
	}

	updated := UpdateCategory{Label: ptrString("Pantallas")}.ApplyTo(original)
	if updated.Label != "Pantallas" {
		t.Fatalf("label was not applied: %q", updated.Label)
	}
	if updated.Description != original.Description {
		t.Fatalf("description changed without being sent: %q", updated.Description)
	}
	if updated.Image == nil || updated.Image.URL != original.Image.URL {
		t.Fatalf("image changed without being sent: %+v", updated.Image)
	}

	// An empty description clears the text; an explicit null clears the image.
	cleared := UpdateCategory{Description: ptrString(""), ClearImage: true}.ApplyTo(original)
	if cleared.Description != "" {
		t.Fatalf("description was not cleared: %q", cleared.Description)
	}
	if cleared.Image != nil {
		t.Fatalf("image was not cleared: %+v", cleared.Image)
	}

	// The slug is the key and never changes.
	if updated.Slug != original.Slug || cleared.Slug != original.Slug {
		t.Fatal("the slug must never change")
	}
}
