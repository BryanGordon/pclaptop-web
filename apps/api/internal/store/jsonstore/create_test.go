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

// loadValidIn is loadValid but also hands back the directory, for the tests that
// have to look at what landed on disk.
func loadValidIn(t *testing.T) (string, *Store) {
	t.Helper()
	dir := t.TempDir()
	writeData(t, dir, map[string]string{
		"products.json":   validProducts,
		"categories.json": validCategories,
		"filters.json":    validFilters,
	})
	s, err := Load(dir, quietLogger())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return dir, s
}

func newProduct(createdAt time.Time) catalog.Product {
	return catalog.Product{
		Slug:      "monitor-27",
		Model:     "Monitor 27",
		Category:  "monitores",
		Price:     catalog.Price{Amount: 220, Currency: "USD"},
		Specs:     []string{"27 pulgadas", "144Hz"},
		Image:     catalog.Image{URL: "/media/monitores/m.webp", Alt: "Monitor 27"},
		Tags:      &catalog.Tags{Brand: "lg"},
		CreatedAt: createdAt,
	}
}

func readProductsFromDisk(t *testing.T, dir string) []catalog.Product {
	t.Helper()
	products, err := readFile[catalog.Product](filepath.Join(dir, productsFile), quietLogger())
	if err != nil {
		t.Fatalf("re-reading %s: %v", productsFile, err)
	}
	return products
}

func TestCreateProductPersistsAndBecomesVisible(t *testing.T) {
	dir, s := loadValidIn(t)
	ctx := context.Background()
	createdAt := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	product := newProduct(createdAt)

	created, err := s.CreateProduct(ctx, product)
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	if created.Slug != product.Slug || !created.CreatedAt.Equal(createdAt) {
		t.Fatalf("unexpected created product: %+v", created)
	}

	// Visible through the same store without a restart...
	if _, err := s.GetProduct(ctx, product.Slug); err != nil {
		t.Fatalf("the created product is not visible: %v", err)
	}

	// ...and on disk, in the order the file already keeps: appended last.
	onDisk := readProductsFromDisk(t, dir)
	if len(onDisk) != 5 {
		t.Fatalf("expected 5 products on disk, got %d", len(onDisk))
	}
	if onDisk[4].Slug != product.Slug {
		t.Fatalf("expected the new product last, got %q", onDisk[4].Slug)
	}

	document, err := os.ReadFile(filepath.Join(dir, productsFile))
	if err != nil {
		t.Fatalf("reading products.json: %v", err)
	}
	if !bytes.HasSuffix(document, []byte("]\n")) {
		t.Fatal("the rewritten file must keep the two-space indentation and a trailing newline")
	}

	// ...and survives a restart, which is the whole point of writing to disk.
	reloaded, err := Load(dir, quietLogger())
	if err != nil {
		t.Fatalf("reloading: %v", err)
	}
	if _, err := reloaded.GetProduct(ctx, product.Slug); err != nil {
		t.Fatalf("the created product was lost on reload: %v", err)
	}
}

func TestCreateProductRejectsDuplicateSlug(t *testing.T) {
	dir, s := loadValidIn(t)
	path := filepath.Join(dir, productsFile)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading products.json: %v", err)
	}

	product := newProduct(time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC))
	product.Slug = "asus-tuf-a15"

	_, err = s.CreateProduct(context.Background(), product)
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	if !strings.Contains(err.Error(), "asus-tuf-a15") {
		t.Fatalf("expected the error to name the slug, got %q", err.Error())
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading products.json: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a rejected create must not touch the file")
	}
}

func TestCreateProductRejectsCatalogueViolations(t *testing.T) {
	tests := []struct {
		name   string
		change func(*catalog.Product)
		want   string
	}{
		{
			name:   "unknown category",
			change: func(p *catalog.Product) { p.Category = "impresoras" },
			want:   `category "impresoras" does not exist`,
		},
		{
			name:   "undeclared brand",
			change: func(p *catalog.Product) { p.Tags = &catalog.Tags{Brand: "lenovo"} },
			want:   `brand "lenovo" is not a declared value`,
		},
		{
			name:   "invalid shape",
			change: func(p *catalog.Product) { p.Specs = nil },
			want:   "the product does not match the catalogue contract",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, s := loadValidIn(t)
			product := newProduct(time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC))
			tt.change(&product)

			_, err := s.CreateProduct(context.Background(), product)
			if !errors.Is(err, store.ErrInvalid) {
				t.Fatalf("expected ErrInvalid, got %v", err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected the error to mention %q, got %q", tt.want, err.Error())
			}
			if _, err := s.GetProduct(context.Background(), product.Slug); !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("a rejected product must not be visible, got %v", err)
			}
		})
	}
}

func TestCreateProductLeavesMemoryUnchangedWhenTheWriteFails(t *testing.T) {
	dir, s := loadValidIn(t)

	// Replace the directory with a file: the store cannot create its temporary
	// file there, so the write fails in a way no permission flag can fake on
	// every platform.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("removing the data directory: %v", err)
	}
	if err := os.WriteFile(dir, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("blocking the data directory: %v", err)
	}

	product := newProduct(time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC))
	if _, err := s.CreateProduct(context.Background(), product); err == nil {
		t.Fatal("expected the write to fail")
	}

	ctx := context.Background()
	if _, err := s.GetProduct(ctx, product.Slug); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the product must not linger in memory after a failed write: %v", err)
	}
	products, err := s.ListProducts(ctx, store.ProductFilter{})
	if err != nil {
		t.Fatalf("ListProducts: %v", err)
	}
	if len(products) != 4 {
		t.Fatalf("expected the snapshot to stay at 4 products, got %d", len(products))
	}
}

func TestCreateProductSerializesConcurrentCreates(t *testing.T) {
	dir, s := loadValidIn(t)
	product := newProduct(time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC))

	const attempts = 8
	var wg sync.WaitGroup
	results := make(chan error, attempts)
	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.CreateProduct(context.Background(), product)
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	successes, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, store.ErrConflict):
			conflicts++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if successes != 1 || conflicts != attempts-1 {
		t.Fatalf("expected exactly one create to win, got %d successes and %d conflicts", successes, conflicts)
	}
	if got := len(readProductsFromDisk(t, dir)); got != 5 {
		t.Fatalf("expected one product appended, file holds %d", got)
	}
}

func TestCreateCategoryPersistsAndRejectsDuplicateSlug(t *testing.T) {
	dir, s := loadValidIn(t)
	ctx := context.Background()
	category := catalog.Category{Slug: "sillas", Label: "Sillas", SortOrder: 3}

	if _, err := s.CreateCategory(ctx, category); err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	if _, err := s.GetCategory(ctx, "sillas"); err != nil {
		t.Fatalf("the created category is not visible: %v", err)
	}

	document, err := os.ReadFile(filepath.Join(dir, categoriesFile))
	if err != nil {
		t.Fatalf("reading categories.json: %v", err)
	}
	if !strings.Contains(string(document), `"slug": "sillas"`) {
		t.Fatalf("the category did not reach the file:\n%s", document)
	}

	if _, err := s.CreateCategory(ctx, category); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
}
