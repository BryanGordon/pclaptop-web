// Package jsonstore is the phase-1 store.Store adapter: it reads the catalogue
// from two JSON files and keeps an immutable in-memory snapshot for the process
// lifetime.
//
// Nothing outside this package knows the data lives in files. Replacing it with
// a Supabase or CMS adapter means writing a new type with the same four methods
// and choosing it in cmd/api.
package jsonstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/store"
)

// File names inside the data directory. They are an implementation detail of
// this adapter, not part of the contract.
const (
	productsFile   = "products.json"
	categoriesFile = "categories.json"
)

// Store is a read-only snapshot loaded once at startup. Reads never touch the
// disk, so they are fast and safe to serve concurrently: every method returns
// copies, never the internal slices.
type Store struct {
	products   []catalog.Product
	categories []catalog.Category

	productIndex  map[string]int
	categoryIndex map[string]int
}

var _ store.Store = (*Store)(nil)

// Load reads and validates both files. A missing file or a missing directory is
// not an error: it logs a warning and yields an empty collection, so the API
// runs before the catalogue exists. A file that exists but is malformed,
// carries unknown fields or breaks a domain rule fails the load, because
// serving half-valid data is worse than refusing to start.
func Load(dir string, log *slog.Logger) (*Store, error) {
	if log == nil {
		log = slog.Default()
	}

	categories, err := readFile[catalog.Category](filepath.Join(dir, categoriesFile), log)
	if err != nil {
		return nil, err
	}
	products, err := readFile[catalog.Product](filepath.Join(dir, productsFile), log)
	if err != nil {
		return nil, err
	}

	if err := catalog.ValidateCategories(categories); err != nil {
		return nil, fmt.Errorf("%s: %w", categoriesFile, err)
	}
	if err := catalog.ValidateProducts(products, categories); err != nil {
		return nil, fmt.Errorf("%s: %w", productsFile, err)
	}

	s := &Store{
		products:      products,
		categories:    categories,
		productIndex:  make(map[string]int, len(products)),
		categoryIndex: make(map[string]int, len(categories)),
	}
	for i, p := range products {
		s.productIndex[p.Slug] = i
	}
	for i, c := range categories {
		s.categoryIndex[c.Slug] = i
	}

	log.Info("catalogue loaded", "products", len(products), "categories", len(categories), "dir", dir)
	return s, nil
}

// readFile decodes one JSON array strictly: unknown fields are rejected so a
// typo in a file (`imageAlt` instead of `image`) surfaces immediately instead of
// silently disappearing.
func readFile[T any](path string, log *slog.Logger) ([]T, error) {
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			log.Warn("data file not found, serving an empty collection", "file", path)
			return nil, nil
		}
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	defer file.Close()

	dec := json.NewDecoder(file)
	dec.DisallowUnknownFields()

	var items []T
	if err := dec.Decode(&items); err != nil {
		return nil, fmt.Errorf("decoding %s: %w", path, err)
	}
	var trailing json.RawMessage
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("decoding %s: unexpected trailing content", path)
	}
	return items, nil
}

// ListProducts returns a copy of every product, or only those in the requested
// category. An unknown category yields an empty list, never an error.
func (s *Store) ListProducts(_ context.Context, filter store.ProductFilter) ([]catalog.Product, error) {
	out := make([]catalog.Product, 0, len(s.products))
	for _, p := range s.products {
		if filter.Category != "" && p.Category != filter.Category {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// GetProduct returns one product by slug, or store.ErrNotFound.
func (s *Store) GetProduct(_ context.Context, slug string) (catalog.Product, error) {
	i, ok := s.productIndex[slug]
	if !ok {
		return catalog.Product{}, store.ErrNotFound
	}
	return s.products[i], nil
}

// ListCategories returns a copy of every category.
func (s *Store) ListCategories(_ context.Context) ([]catalog.Category, error) {
	out := make([]catalog.Category, len(s.categories))
	copy(out, s.categories)
	return out, nil
}

// GetCategory returns one category by slug, or store.ErrNotFound.
func (s *Store) GetCategory(_ context.Context, slug string) (catalog.Category, error) {
	i, ok := s.categoryIndex[slug]
	if !ok {
		return catalog.Category{}, store.ErrNotFound
	}
	return s.categories[i], nil
}
