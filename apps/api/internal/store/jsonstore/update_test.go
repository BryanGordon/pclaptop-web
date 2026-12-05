package jsonstore

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/store"
)

func strPtr(value string) *string { return &value }

func intPtr(value int) *int { return &value }

func readCategoriesFromDisk(t *testing.T, dir string) []catalog.Category {
	t.Helper()
	categories, err := readFile[catalog.Category](filepath.Join(dir, categoriesFile), quietLogger())
	if err != nil {
		t.Fatalf("re-reading %s: %v", categoriesFile, err)
	}
	return categories
}

// TestUpdateProductPersistsAndKeepsIdentity pins the whole write path: the merge
// lands in memory and on disk, survives a restart, and never touches the slug,
// the creation date or the price currency.
func TestUpdateProductPersistsAndKeepsIdentity(t *testing.T) {
	dir, s := loadValidIn(t)
	ctx := context.Background()

	before, err := s.GetProduct(ctx, "asus-tuf-a15")
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}

	updated, err := s.UpdateProduct(ctx, "asus-tuf-a15", catalog.UpdateProduct{
		Model:   strPtr("Asus TUF A15 (2026)"),
		Price:   &catalog.PriceUpdate{Amount: 1399},
		OnOffer: ptrBool(false),
	})
	if err != nil {
		t.Fatalf("UpdateProduct: %v", err)
	}
	if updated.Model != "Asus TUF A15 (2026)" || updated.Price.Amount != 1399 {
		t.Fatalf("unexpected updated product: %+v", updated)
	}
	if updated.Price.Currency != "USD" {
		t.Fatalf("the currency must not change, got %q", updated.Price.Currency)
	}
	if updated.Slug != before.Slug || !updated.CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("the identity fields changed: before %+v, after %+v", before, updated)
	}
	if updated.Category != before.Category || !equalStrings(updated.Specs, before.Specs) {
		t.Fatalf("an absent field changed: before %+v, after %+v", before, updated)
	}

	// Visible through the same store...
	got, err := s.GetProduct(ctx, "asus-tuf-a15")
	if err != nil || got.Model != "Asus TUF A15 (2026)" {
		t.Fatalf("the update is not visible: %+v, %v", got, err)
	}

	// ...on disk, in the same position...
	onDisk := readProductsFromDisk(t, dir)
	if len(onDisk) != 4 || onDisk[0].Slug != "asus-tuf-a15" || onDisk[0].Model != "Asus TUF A15 (2026)" {
		t.Fatalf("unexpected products.json: %+v", onDisk)
	}

	// ...and after a restart.
	reloaded, err := Load(dir, quietLogger())
	if err != nil {
		t.Fatalf("reloading: %v", err)
	}
	if got, err := reloaded.GetProduct(ctx, "asus-tuf-a15"); err != nil || got.Price.Amount != 1399 {
		t.Fatalf("the update was lost on reload: %+v, %v", got, err)
	}
}

// TestUpdateProductClearsOptionalObjects pins the null-clearing rule at the
// store boundary.
func TestUpdateProductClearsOptionalObjects(t *testing.T) {
	dir, s := loadValidIn(t)
	ctx := context.Background()

	if _, err := s.UpdateProduct(ctx, "asus-tuf-a15", catalog.UpdateProduct{
		ClearTags:       true,
		ClearOfferPrice: true,
	}); err != nil {
		t.Fatalf("UpdateProduct: %v", err)
	}

	got, err := s.GetProduct(ctx, "asus-tuf-a15")
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}
	if got.Tags != nil || got.OfferPrice != nil {
		t.Fatalf("the optional objects were not cleared: %+v", got)
	}

	onDisk := readProductsFromDisk(t, dir)
	if onDisk[0].Tags != nil || onDisk[0].OfferPrice != nil {
		t.Fatalf("the cleared objects are still on disk: %+v", onDisk[0])
	}
}

// TestUpdateProductImageDimensions pins the one derived rule: the same URL keeps
// the server-known dimensions, a new URL resets them because they described the
// previous file.
func TestUpdateProductImageDimensions(t *testing.T) {
	_, s := loadValidIn(t)
	ctx := context.Background()

	product := newProduct(time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC))
	product.Slug = "monitor-27"
	product.Image = catalog.Image{URL: "/media/monitores/m.webp", Alt: "Monitor 27", Width: intPtr(800), Height: intPtr(600)}
	if _, err := s.CreateProduct(ctx, product); err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}

	kept, err := s.UpdateProduct(ctx, "monitor-27", catalog.UpdateProduct{
		Image: &catalog.NewImage{URL: "/media/monitores/m.webp", Alt: "Monitor 27 (nuevo)"},
	})
	if err != nil {
		t.Fatalf("UpdateProduct: %v", err)
	}
	if kept.Image.Width == nil || *kept.Image.Width != 800 || kept.Image.Alt != "Monitor 27 (nuevo)" {
		t.Fatalf("the same URL must keep the dimensions: %+v", kept.Image)
	}

	reset, err := s.UpdateProduct(ctx, "monitor-27", catalog.UpdateProduct{
		Image: &catalog.NewImage{URL: "/media/monitores/m-2026.webp", Alt: "Monitor 27"},
	})
	if err != nil {
		t.Fatalf("UpdateProduct: %v", err)
	}
	if reset.Image.Width != nil || reset.Image.Height != nil {
		t.Fatalf("a new URL must reset the dimensions: %+v", reset.Image)
	}
}

func TestUpdateProductRejectsUnknownSlug(t *testing.T) {
	dir, s := loadValidIn(t)
	path := filepath.Join(dir, productsFile)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading products.json: %v", err)
	}

	if _, err := s.UpdateProduct(context.Background(), "nope", catalog.UpdateProduct{Model: strPtr("X")}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading products.json: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a missing slug must not touch the file")
	}
}

func TestUpdateProductRejectsCatalogueViolation(t *testing.T) {
	dir, s := loadValidIn(t)
	path := filepath.Join(dir, productsFile)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading products.json: %v", err)
	}

	_, err = s.UpdateProduct(context.Background(), "asus-tuf-a15", catalog.UpdateProduct{
		Category: strPtr("impresoras"),
	})
	if !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("expected ErrInvalid, got %v", err)
	}
	if err == nil || !strings.Contains(err.Error(), "impresoras") {
		t.Fatalf("expected the error to name the missing category, got %v", err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading products.json: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a rejected update must not touch the file")
	}

	// Memory also kept the stored category.
	got, err := s.GetProduct(context.Background(), "asus-tuf-a15")
	if err != nil || got.Category != "equipos" {
		t.Fatalf("a rejected update changed memory: %+v, %v", got, err)
	}
}

func TestUpdateProductLeavesMemoryUnchangedWhenTheWriteFails(t *testing.T) {
	dir, s := loadValidIn(t)

	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("removing the data directory: %v", err)
	}
	if err := os.WriteFile(dir, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("blocking the data directory: %v", err)
	}

	if _, err := s.UpdateProduct(context.Background(), "asus-tuf-a15", catalog.UpdateProduct{Model: strPtr("X")}); err == nil {
		t.Fatal("expected the write to fail")
	}

	got, err := s.GetProduct(context.Background(), "asus-tuf-a15")
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}
	if got.Model != "Asus TUF A15" {
		t.Fatalf("a failed write must leave memory unchanged, got %q", got.Model)
	}
}

// TestUpdateProductSerializesConcurrentUpdates pins the merge-under-lock rule:
// two updates that touch different fields both land, instead of one applying its
// fields over a stale copy and dropping the other.
func TestUpdateProductSerializesConcurrentUpdates(t *testing.T) {
	_, s := loadValidIn(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, update := range []catalog.UpdateProduct{
		{Model: strPtr("Modelo concurrente")},
		{Price: &catalog.PriceUpdate{Amount: 777}},
	} {
		wg.Add(1)
		go func(update catalog.UpdateProduct) {
			defer wg.Done()
			_, err := s.UpdateProduct(ctx, "asus-tuf-a15", update)
			errs <- err
		}(update)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent update failed: %v", err)
		}
	}

	got, err := s.GetProduct(ctx, "asus-tuf-a15")
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}
	if got.Model != "Modelo concurrente" || got.Price.Amount != 777 {
		t.Fatalf("one update overwrote the other: %+v", got)
	}
}

func TestUpdateCategoryPersistsAndClears(t *testing.T) {
	dir, s := loadValidIn(t)
	ctx := context.Background()

	updated, err := s.UpdateCategory(ctx, "equipos", catalog.UpdateCategory{
		Label:       strPtr("Equipos y laptops"),
		Description: strPtr(""),
	})
	if err != nil {
		t.Fatalf("UpdateCategory: %v", err)
	}
	if updated.Label != "Equipos y laptops" || updated.Description != "" {
		t.Fatalf("unexpected updated category: %+v", updated)
	}
	if updated.Slug != "equipos" {
		t.Fatalf("the slug must not change, got %q", updated.Slug)
	}

	onDisk := readCategoriesFromDisk(t, dir)
	if onDisk[0].Label != "Equipos y laptops" || onDisk[0].Description != "" {
		t.Fatalf("the update is not on disk: %+v", onDisk[0])
	}

	// Set an image, then clear it with the explicit-null flag.
	if _, err := s.UpdateCategory(ctx, "equipos", catalog.UpdateCategory{
		Image: &catalog.NewImage{URL: "/media/equipos.webp", Alt: "Equipos"},
	}); err != nil {
		t.Fatalf("UpdateCategory image: %v", err)
	}
	cleared, err := s.UpdateCategory(ctx, "equipos", catalog.UpdateCategory{ClearImage: true})
	if err != nil {
		t.Fatalf("UpdateCategory clear image: %v", err)
	}
	if cleared.Image != nil {
		t.Fatalf("the image was not cleared: %+v", cleared.Image)
	}

	reloaded, err := Load(dir, quietLogger())
	if err != nil {
		t.Fatalf("reloading: %v", err)
	}
	got, err := reloaded.GetCategory(ctx, "equipos")
	if err != nil || got.Label != "Equipos y laptops" || got.Image != nil {
		t.Fatalf("the update was lost on reload: %+v, %v", got, err)
	}
}

func TestUpdateCategoryRejectsUnknownSlugAndInvalidShape(t *testing.T) {
	_, s := loadValidIn(t)
	ctx := context.Background()

	if _, err := s.UpdateCategory(ctx, "nope", catalog.UpdateCategory{Label: strPtr("X")}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if _, err := s.UpdateCategory(ctx, "equipos", catalog.UpdateCategory{Label: strPtr("   ")}); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("expected ErrInvalid, got %v", err)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
