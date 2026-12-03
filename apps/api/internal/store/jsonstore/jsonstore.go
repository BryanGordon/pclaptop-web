// Package jsonstore is the phase-1 store.Store adapter: it reads the catalogue
// from JSON files and keeps an immutable in-memory snapshot for the process
// lifetime.
//
// Nothing outside this package knows the data lives in files. Replacing it with
// a Supabase or CMS adapter means writing a new type with the same methods and
// choosing it in cmd/api.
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
	filtersFile    = "filters.json"
)

// Store is a read-only snapshot loaded once at startup. Reads never touch the
// disk, so they are fast and safe to serve concurrently: every method returns
// copies, never the internal slices.
type Store struct {
	products   []catalog.Product
	categories []catalog.Category
	vocabulary catalog.FilterVocabulary

	productIndex  map[string]int
	categoryIndex map[string]int
}

var _ store.Store = (*Store)(nil)

// Load reads and validates the files. A missing file or a missing directory is
// not an error: it logs a warning and yields an empty collection (or an
// unconstrained vocabulary), so the API runs before the catalogue exists. A file
// that exists but is malformed, carries unknown fields or breaks a domain rule
// fails the load, because serving half-valid data is worse than refusing to
// start.
func Load(dir string, log *slog.Logger) (*Store, error) {
	if log == nil {
		log = slog.Default()
	}

	vocabulary, err := readVocabulary(filepath.Join(dir, filtersFile), log)
	if err != nil {
		return nil, err
	}
	if err := vocabulary.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", filtersFile, err)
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
	if err := catalog.ValidateProducts(products, categories, vocabulary); err != nil {
		return nil, fmt.Errorf("%s: %w", productsFile, err)
	}

	s := &Store{
		products:      products,
		categories:    categories,
		vocabulary:    vocabulary,
		productIndex:  make(map[string]int, len(products)),
		categoryIndex: make(map[string]int, len(categories)),
	}
	for i, p := range products {
		s.productIndex[p.Slug] = i
	}
	for i, c := range categories {
		s.categoryIndex[c.Slug] = i
	}

	log.Info("catalogue loaded",
		"products", len(products),
		"categories", len(categories),
		"filterFacets", len(catalog.Facets()),
		"dir", dir,
	)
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

// readVocabulary decodes the filter vocabulary. A missing file leaves it empty,
// which only shape-checks tag values: the catalogue still works while its
// vocabulary has not been declared yet.
func readVocabulary(path string, log *slog.Logger) (catalog.FilterVocabulary, error) {
	var vocabulary catalog.FilterVocabulary

	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			log.Warn("filter vocabulary not found, tag values are only shape-checked", "file", path)
			return vocabulary, nil
		}
		return vocabulary, fmt.Errorf("opening %s: %w", path, err)
	}
	defer file.Close()

	dec := json.NewDecoder(file)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&vocabulary); err != nil {
		return vocabulary, fmt.Errorf("decoding %s: %w", path, err)
	}
	var trailing json.RawMessage
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return vocabulary, fmt.Errorf("decoding %s: unexpected trailing content", path)
	}
	return vocabulary, nil
}

// ListProducts returns a copy of every product that matches the filter. Every
// populated field must match; a slice accepts any of its values. An unknown
// category or tag value yields an empty list, never an error: the HTTP layer
// already rejected values the vocabulary does not declare.
func (s *Store) ListProducts(_ context.Context, filter store.ProductFilter) ([]catalog.Product, error) {
	out := make([]catalog.Product, 0, len(s.products))
	for _, p := range s.products {
		if !matchesProduct(p, filter) {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

func matchesProduct(p catalog.Product, filter store.ProductFilter) bool {
	if filter.Category != "" && p.Category != filter.Category {
		return false
	}

	brand, cpu, gpuSeries, ram := "", "", "", ""
	var storage []string
	if p.Tags != nil {
		brand = p.Tags.Brand
		cpu = p.Tags.CPU
		gpuSeries = p.Tags.GPUSeries
		ram = p.Tags.RAM
		storage = p.Tags.Storage
	}

	if !matchesOneOf(filter.Brands, brand) ||
		!matchesOneOf(filter.CPUs, cpu) ||
		!matchesOneOf(filter.GPUSeries, gpuSeries) ||
		!matchesOneOf(filter.RAM, ram) ||
		!matchesOneOfAny(filter.Storage, storage) {
		return false
	}

	if filter.Offer != nil && p.OnOffer != *filter.Offer {
		return false
	}
	if filter.CreatedAfter != nil && p.CreatedAt.Before(*filter.CreatedAfter) {
		return false
	}
	if filter.CreatedBefore != nil && !p.CreatedAt.Before(*filter.CreatedBefore) {
		return false
	}
	if filter.PriceMin != nil && p.Price.Amount < *filter.PriceMin {
		return false
	}
	if filter.PriceMax != nil && p.Price.Amount > *filter.PriceMax {
		return false
	}
	return true
}

// matchesOneOf reports whether value is one of the selected ones. An empty
// selection is not a constraint.
func matchesOneOf(selected []string, value string) bool {
	if len(selected) == 0 {
		return true
	}
	for _, candidate := range selected {
		if candidate == value {
			return true
		}
	}
	return false
}

// matchesOneOfAny is the same rule for a facet a product can repeat: any of the
// product's values is enough.
func matchesOneOfAny(selected, values []string) bool {
	if len(selected) == 0 {
		return true
	}
	for _, value := range values {
		if matchesOneOf(selected, value) {
			return true
		}
	}
	return false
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

// Vocabulary returns a copy of the declared filter vocabulary.
func (s *Store) Vocabulary(_ context.Context) (catalog.FilterVocabulary, error) {
	return catalog.FilterVocabulary{
		Brand:     append([]string(nil), s.vocabulary.Brand...),
		CPU:       append([]string(nil), s.vocabulary.CPU...),
		GPUSeries: append([]string(nil), s.vocabulary.GPUSeries...),
		RAM:       append([]string(nil), s.vocabulary.RAM...),
		Storage:   append([]string(nil), s.vocabulary.Storage...),
	}, nil
}
