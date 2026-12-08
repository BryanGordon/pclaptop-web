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
	"time"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/store"
)

const validCategories = `[
  {"slug": "equipos", "label": "Equipos", "description": "Laptops y desktops."},
  {"slug": "monitores", "label": "Monitores"}
]`

const validFilters = `{
  "brand": ["asus", "hp", "lg"],
  "cpu": ["intel", "amd"],
  "gpuSeries": ["30", "50"],
  "ram": ["8", "16", "64"],
  "storage": ["512gb", "1tb", "over-1tb"]
}`

const validProducts = `[
  {
    "slug": "asus-tuf-a15",
    "model": "Asus TUF A15",
    "category": "equipos",
    "price": {"amount": 1450, "currency": "USD"},
    "specs": ["AMD Ryzen 7 7435HS", "8GB RAM"],
    "image": {"url": "/media/pcs/tuf.webp", "alt": "Laptop Asus TUF A15"},
    "tags": {"brand": "asus", "cpu": "amd", "gpuSeries": "30", "ram": "8", "storage": ["512gb"]},
    "createdAt": "2026-11-01T00:00:00Z"
  },
  {
    "slug": "lg-ultragear-24",
    "model": "LG UltraGear 24",
    "category": "monitores",
    "price": {"amount": 210, "currency": "USD"},
    "specs": ["24 pulgadas", "144Hz"],
    "image": {"url": "/media/monitores/lg.webp", "alt": "Monitor LG UltraGear"},
    "tags": {"brand": "lg"},
    "createdAt": "2025-01-01T00:00:00Z"
  },
  {
    "slug": "asus-v16",
    "model": "Asus V16",
    "category": "equipos",
    "price": {"amount": 1500, "currency": "USD"},
    "specs": ["Intel Core 7 240H", "16GB RAM"],
    "image": {"url": "/media/pcs/v16.webp", "alt": "Laptop Asus V16"},
    "tags": {"brand": "asus", "cpu": "intel", "gpuSeries": "50", "ram": "16", "storage": ["1tb"]},
    "createdAt": "2026-11-25T00:00:00Z",
    "onOffer": true
  },
  {
    "slug": "hp-omen-max-16",
    "model": "HP Omen Max 16",
    "category": "equipos",
    "price": {"amount": 3400, "currency": "USD"},
    "specs": ["Intel Core Ultra 9 275HX", "64GB RAM"],
    "image": {"url": "/media/pcs/omen.webp", "alt": "Laptop HP Omen Max 16"},
    "tags": {"brand": "hp", "cpu": "intel", "gpuSeries": "50", "ram": "64", "storage": ["1tb", "over-1tb"]},
    "createdAt": "2025-06-01T00:00:00Z"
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
		"filters.json":    validFilters,
	})
	s, err := Load(dir, quietLogger())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func mustDate(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("parsing %q: %v", value, err)
	}
	return parsed
}

func slugs(products []catalog.Product) []string {
	out := make([]string, len(products))
	for i, p := range products {
		out[i] = p.Slug
	}
	return out
}

func TestLoadReadsEveryFile(t *testing.T) {
	s := loadValid(t)
	ctx := context.Background()

	products, err := s.ListProducts(ctx, store.ProductFilter{})
	if err != nil {
		t.Fatalf("ListProducts: %v", err)
	}
	if len(products) != 4 {
		t.Fatalf("expected 4 products, got %d", len(products))
	}
	if products[0].Slug != "asus-tuf-a15" {
		t.Fatalf("unexpected first product: %q", products[0].Slug)
	}
	if products[0].Price.Currency != "USD" {
		t.Fatalf("price currency was not decoded: %+v", products[0].Price)
	}
	if products[0].Tags == nil || products[0].Tags.Brand != "asus" {
		t.Fatalf("tags were not decoded: %+v", products[0].Tags)
	}

	categories, err := s.ListCategories(ctx)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if len(categories) != 2 {
		t.Fatalf("expected 2 categories, got %d", len(categories))
	}

	vocabulary, err := s.Vocabulary(ctx)
	if err != nil {
		t.Fatalf("Vocabulary: %v", err)
	}
	if len(vocabulary.Brand) != 3 || vocabulary.Storage[2] != "over-1tb" {
		t.Fatalf("unexpected vocabulary: %+v", vocabulary)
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

func TestListProductsFiltersByTagsAndPrice(t *testing.T) {
	s := loadValid(t)
	ctx := context.Background()

	tests := []struct {
		name   string
		filter store.ProductFilter
		want   []string
	}{
		{
			name:   "brand accepts any selected value",
			filter: store.ProductFilter{Brands: []string{"hp", "lg"}},
			want:   []string{"lg-ultragear-24", "hp-omen-max-16"},
		},
		{
			name:   "ram",
			filter: store.ProductFilter{RAM: []string{"16", "64"}},
			want:   []string{"asus-v16", "hp-omen-max-16"},
		},
		{
			name:   "storage matches any of the product's disks",
			filter: store.ProductFilter{Storage: []string{"over-1tb"}},
			want:   []string{"hp-omen-max-16"},
		},
		{
			name:   "facets are ANDed",
			filter: store.ProductFilter{Brands: []string{"asus"}, CPUs: []string{"intel"}},
			want:   []string{"asus-v16"},
		},
		{
			name:   "price range",
			filter: store.ProductFilter{PriceMin: ptrFloat(1000), PriceMax: ptrFloat(2000)},
			want:   []string{"asus-tuf-a15", "asus-v16"},
		},
		{
			name:   "offer flag",
			filter: store.ProductFilter{Offer: ptrBool(true)},
			want:   []string{"asus-v16"},
		},
		{
			name:   "not on offer",
			filter: store.ProductFilter{Offer: ptrBool(false)},
			want:   []string{"asus-tuf-a15", "lg-ultragear-24", "hp-omen-max-16"},
		},
		{
			name:   "created after",
			filter: store.ProductFilter{CreatedAfter: ptrTime(mustDate(t, "2026-11-20T00:00:00Z"))},
			want:   []string{"asus-v16"},
		},
		{
			name:   "created before",
			filter: store.ProductFilter{CreatedBefore: ptrTime(mustDate(t, "2026-11-20T00:00:00Z"))},
			want:   []string{"asus-tuf-a15", "lg-ultragear-24", "hp-omen-max-16"},
		},
		{
			name:   "unknown tag value matches nothing",
			filter: store.ProductFilter{Brands: []string{"lenovo"}},
			want:   nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.ListProducts(ctx, tt.filter)
			if err != nil {
				t.Fatalf("ListProducts: %v", err)
			}
			gotSlugs := slugs(got)
			if len(gotSlugs) != len(tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, gotSlugs)
			}
			for i := range tt.want {
				if gotSlugs[i] != tt.want[i] {
					t.Fatalf("expected %v, got %v", tt.want, gotSlugs)
				}
			}
		})
	}
}

func TestListProductsSorts(t *testing.T) {
	s := loadValid(t)
	ctx := context.Background()

	tests := []struct {
		name string
		sort store.ProductSort
		want []string
	}{
		{
			name: "name",
			sort: store.SortName,
			want: []string{"asus-tuf-a15", "asus-v16", "hp-omen-max-16", "lg-ultragear-24"},
		},
		{
			name: "recent",
			sort: store.SortRecent,
			want: []string{"asus-v16", "asus-tuf-a15", "hp-omen-max-16", "lg-ultragear-24"},
		},
		{
			name: "default keeps store order",
			sort: store.SortDefault,
			want: []string{"asus-tuf-a15", "lg-ultragear-24", "asus-v16", "hp-omen-max-16"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.ListProducts(ctx, store.ProductFilter{Sort: tt.sort})
			if err != nil {
				t.Fatalf("ListProducts: %v", err)
			}
			gotSlugs := slugs(got)
			if len(gotSlugs) != len(tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, gotSlugs)
			}
			for i := range tt.want {
				if gotSlugs[i] != tt.want[i] {
					t.Fatalf("expected %v, got %v", tt.want, gotSlugs)
				}
			}
		})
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
	if c.Label != "Monitores" {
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

func TestLoadWithoutVocabularyOnlyShapeChecksTags(t *testing.T) {
	dir := t.TempDir()
	writeData(t, dir, map[string]string{
		"categories.json": validCategories,
		"products.json": `[{"slug":"a","model":"A","category":"equipos","price":{"amount":1,"currency":"USD"},` +
			`"specs":["x"],"image":{"url":"u","alt":"a"},"tags":{"brand":"lenovo"},"createdAt":"2026-12-01T00:00:00Z"}]`,
	})
	if _, err := Load(dir, quietLogger()); err != nil {
		t.Fatalf("expected an undeclared facet to accept any value, got %v", err)
	}
}

func TestLoadRejectsUndeclaredTag(t *testing.T) {
	dir := t.TempDir()
	writeData(t, dir, map[string]string{
		"categories.json": validCategories,
		"filters.json":    validFilters,
		"products.json": `[{"slug":"a","model":"A","category":"equipos","price":{"amount":1,"currency":"USD"},` +
			`"specs":["x"],"image":{"url":"u","alt":"a"},"tags":{"brand":"lenovo"},"createdAt":"2026-12-01T00:00:00Z"}]`,
	})
	_, err := Load(dir, quietLogger())
	if err == nil {
		t.Fatal("expected a vocabulary error, got nil")
	}
	if !strings.Contains(err.Error(), `brand "lenovo" is not a declared value`) {
		t.Fatalf("unexpected error: %q", err.Error())
	}
}

func TestLoadRejectsInvalidVocabulary(t *testing.T) {
	dir := t.TempDir()
	writeData(t, dir, map[string]string{
		"filters.json": `{"brand": ["Asus"], "color": ["red"]}`,
	})
	_, err := Load(dir, quietLogger())
	if err == nil {
		t.Fatal("expected a vocabulary error, got nil")
	}
	if !strings.Contains(err.Error(), "filters.json") {
		t.Fatalf("expected the error to name the file, got %q", err.Error())
	}
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	dir := t.TempDir()
	writeData(t, dir, map[string]string{
		"categories.json": validCategories,
		"products.json": `[{"slug":"a","model":"A","category":"equipos","price":{"amount":1,"currency":"USD"},` +
			`"specs":["x"],"image":{"url":"u","alt":"a"},"createdAt":"2026-12-01T00:00:00Z","featured":true}]`,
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
		"products.json": `[{"slug":"a","model":"","category":"equipos","price":{"amount":1,"currency":"USD"},` +
			`"specs":["x"],"image":{"url":"u","alt":"a"},"createdAt":"2026-12-01T00:00:00Z"}]`,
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
		"products.json": `[{"slug":"a","model":"A","category":"impresoras","price":{"amount":1,"currency":"USD"},` +
			`"specs":["x"],"image":{"url":"u","alt":"a"},"createdAt":"2026-12-01T00:00:00Z"}]`,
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
		"products.json": `[{"slug":"a","model":"A","category":"equipos","price":{"amount":1,"currency":"USD"},` +
			`"specs":["x"],"image":{"url":"u","alt":"a"},"createdAt":"2026-12-01T00:00:00Z"},` +
			`{"slug":"a","model":"B","category":"equipos","price":{"amount":1,"currency":"USD"},` +
			`"specs":["x"],"image":{"url":"u","alt":"a"},"createdAt":"2026-12-01T00:00:00Z"}]`,
	})
	_, err := Load(dir, quietLogger())
	if err == nil {
		t.Fatal("expected a duplicate error, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected a duplicate error, got %q", err.Error())
	}
}

func ptrBool(value bool) *bool        { return &value }
func ptrFloat(value float64) *float64 { return &value }
func ptrTime(value time.Time) *time.Time {
	return &value
}
