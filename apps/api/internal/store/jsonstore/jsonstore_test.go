package jsonstore

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pclaptop/api/internal/store"
)

const validCategories = `[
  {"slug": "equipos", "label": "Equipos", "description": "Laptops y desktops."},
  {"slug": "monitores", "label": "Monitores", "sortOrder": 2}
]`

const validProducts = `[
  {
    "slug": "asus-tuf-a15",
    "model": "Asus TUF A15",
    "category": "equipos",
    "price": {"amount": 1450, "currency": "USD"},
    "specs": ["AMD Ryzen 7 7435HS", "8GB RAM"],
    "image": {"url": "/media/pcs/tuf.webp", "alt": "Laptop Asus TUF A15"}
  },
  {
    "slug": "lg-ultragear-24",
    "model": "LG UltraGear 24",
    "category": "monitores",
    "price": {"amount": 210, "currency": "USD"},
    "specs": ["24 pulgadas", "144Hz"],
    "image": {"url": "/media/monitores/lg.webp", "alt": "Monitor LG UltraGear"}
  }
]`

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func writeData(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
}

func loadValid(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	writeData(t, dir, map[string]string{
		"products.json":   validProducts,
		"categories.json": validCategories,
	})
	s, err := Load(dir, quietLogger())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func TestLoadReadsBothFiles(t *testing.T) {
	s := loadValid(t)
	ctx := context.Background()

	products, err := s.ListProducts(ctx, store.ProductFilter{})
	if err != nil {
		t.Fatalf("ListProducts: %v", err)
	}
	if len(products) != 2 {
		t.Fatalf("expected 2 products, got %d", len(products))
	}
	if products[0].Slug != "asus-tuf-a15" {
		t.Fatalf("unexpected first product: %q", products[0].Slug)
	}
	if products[0].Price.Currency != "USD" {
		t.Fatalf("price currency was not decoded: %+v", products[0].Price)
	}

	categories, err := s.ListCategories(ctx)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if len(categories) != 2 {
		t.Fatalf("expected 2 categories, got %d", len(categories))
	}
}

func TestListProductsFiltersByCategory(t *testing.T) {
	s := loadValid(t)

	monitores, err := s.ListProducts(context.Background(), store.ProductFilter{Category: "monitores"})
	if err != nil {
		t.Fatalf("ListProducts: %v", err)
	}
	if len(monitores) != 1 || monitores[0].Slug != "lg-ultragear-24" {
		t.Fatalf("unexpected filtered list: %+v", monitores)
	}

	none, err := s.ListProducts(context.Background(), store.ProductFilter{Category: "impresoras"})
	if err != nil {
		t.Fatalf("an unknown category should not fail: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("expected an empty list, got %d", len(none))
	}
}

func TestGetProduct(t *testing.T) {
	s := loadValid(t)
	ctx := context.Background()

	p, err := s.GetProduct(ctx, "asus-tuf-a15")
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}
	if p.Model != "Asus TUF A15" {
		t.Fatalf("unexpected product: %+v", p)
	}

	if _, err := s.GetProduct(ctx, "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestGetCategory(t *testing.T) {
	s := loadValid(t)
	ctx := context.Background()

	c, err := s.GetCategory(ctx, "monitores")
	if err != nil {
		t.Fatalf("GetCategory: %v", err)
	}
	if c.Label != "Monitores" || c.SortOrder != 2 {
		t.Fatalf("unexpected category: %+v", c)
	}

	if _, err := s.GetCategory(ctx, "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestLoadWithoutDataFilesStartsEmpty(t *testing.T) {
	s, err := Load(t.TempDir(), quietLogger())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	products, err := s.ListProducts(context.Background(), store.ProductFilter{})
	if err != nil {
		t.Fatalf("ListProducts: %v", err)
	}
	if len(products) != 0 {
		t.Fatalf("expected no products, got %d", len(products))
	}
}

func TestLoadWithoutDataDirectoryStartsEmpty(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "missing"), quietLogger())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	categories, err := s.ListCategories(context.Background())
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if len(categories) != 0 {
		t.Fatalf("expected no categories, got %d", len(categories))
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	dir := t.TempDir()
	writeData(t, dir, map[string]string{
		"categories.json": validCategories,
		"products.json":   `[{"slug":"a","model":"A","category":"equipos","price":{"amount":1,"currency":"USD"},"specs":["x"],"image":{"url":"u","alt":"a"},"featured":true}]`,
	})
	_, err := Load(dir, quietLogger())
	if err == nil {
		t.Fatal("expected an error for an unknown field, got nil")
	}
	if !strings.Contains(err.Error(), "featured") {
		t.Fatalf("expected the error to name the unknown field, got %q", err.Error())
	}
}

func TestLoadRejectsMalformedJSON(t *testing.T) {
	dir := t.TempDir()
	writeData(t, dir, map[string]string{"products.json": `[{"slug":`})
	_, err := Load(dir, quietLogger())
	if err == nil {
		t.Fatal("expected an error for malformed JSON, got nil")
	}
}

func TestLoadRejectsInvalidData(t *testing.T) {
	dir := t.TempDir()
	writeData(t, dir, map[string]string{
		"categories.json": validCategories,
		"products.json":   `[{"slug":"a","model":"","category":"equipos","price":{"amount":1,"currency":"USD"},"specs":["x"],"image":{"url":"u","alt":"a"}}]`,
	})
	_, err := Load(dir, quietLogger())
	if err == nil {
		t.Fatal("expected a validation error, got nil")
	}
	if !strings.Contains(err.Error(), "products[0]") {
		t.Fatalf("expected the error to point at the product, got %q", err.Error())
	}
}

func TestLoadRejectsUndeclaredCategory(t *testing.T) {
	dir := t.TempDir()
	writeData(t, dir, map[string]string{
		"categories.json": validCategories,
		"products.json":   `[{"slug":"a","model":"A","category":"impresoras","price":{"amount":1,"currency":"USD"},"specs":["x"],"image":{"url":"u","alt":"a"}}]`,
	})
	_, err := Load(dir, quietLogger())
	if err == nil {
		t.Fatal("expected a referential integrity error, got nil")
	}
	if !strings.Contains(err.Error(), "impresoras") {
		t.Fatalf("expected the error to name the missing category, got %q", err.Error())
	}
}

func TestLoadRejectsDuplicateSlugs(t *testing.T) {
	dir := t.TempDir()
	writeData(t, dir, map[string]string{
		"categories.json": validCategories,
		"products.json":   `[{"slug":"a","model":"A","category":"equipos","price":{"amount":1,"currency":"USD"},"specs":["x"],"image":{"url":"u","alt":"a"}},{"slug":"a","model":"B","category":"equipos","price":{"amount":1,"currency":"USD"},"specs":["x"],"image":{"url":"u","alt":"a"}}]`,
	})
	_, err := Load(dir, quietLogger())
	if err == nil {
		t.Fatal("expected a duplicate error, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected a duplicate error, got %q", err.Error())
	}
}
