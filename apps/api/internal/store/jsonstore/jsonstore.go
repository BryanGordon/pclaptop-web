// Package jsonstore is the phase-1 store.Store adapter: it keeps the catalogue
// in memory, hydrates it from JSON files at startup and writes every change back
// to those files before making it visible.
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
	"sort"
	"strings"
	"sync"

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

// Store keeps the catalogue in memory and mirrors every change to the JSON files
// it was loaded from.
//
// Reads take a read lock and return copies, so serving never touches the disk.
// Writes take the write lock, check the catalogue-wide rules against the current
// snapshot, rewrite the file atomically and only then swap the in-memory copy: a
// failed write leaves memory and disk agreeing with each other, and a reader
// never sees half an array.
type Store struct {
	dir string

	mu         sync.RWMutex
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
		dir:           dir,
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
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]catalog.Product, 0, len(s.products))
	for _, p := range s.products {
		if !matchesProduct(p, filter) {
			continue
		}
		out = append(out, p)
	}
	sortProducts(out, filter.Sort)
	return out, nil
}

// sortProducts applies the requested order after filtering. The empty sort and
// any value this adapter does not know keep the store's natural order; the HTTP
// layer rejects unknown values before they reach here.
func sortProducts(products []catalog.Product, order store.ProductSort) {
	switch order {
	case store.SortName:
		sort.SliceStable(products, func(i, j int) bool {
			return productNameLess(products[i], products[j])
		})
	case store.SortRecent:
		sort.SliceStable(products, func(i, j int) bool {
			left, right := products[i], products[j]
			if !left.CreatedAt.Equal(right.CreatedAt) {
				return left.CreatedAt.After(right.CreatedAt)
			}
			return productNameLess(left, right)
		})
	}
}

// productNameLess compares the visible model name case-insensitively and falls
// back to the slug so two products with the same name still have a stable order.
func productNameLess(left, right catalog.Product) bool {
	leftName := strings.ToLower(left.Model)
	rightName := strings.ToLower(right.Model)
	if leftName != rightName {
		return leftName < rightName
	}
	return left.Slug < right.Slug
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
	s.mu.RLock()
	defer s.mu.RUnlock()

	i, ok := s.productIndex[slug]
	if !ok {
		return catalog.Product{}, store.ErrNotFound
	}
	return s.products[i], nil
}

// ListCategories returns a copy of every category.
func (s *Store) ListCategories(_ context.Context) ([]catalog.Category, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]catalog.Category, len(s.categories))
	copy(out, s.categories)
	return out, nil
}

// GetCategory returns one category by slug, or store.ErrNotFound.
func (s *Store) GetCategory(_ context.Context, slug string) (catalog.Category, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	i, ok := s.categoryIndex[slug]
	if !ok {
		return catalog.Category{}, store.ErrNotFound
	}
	return s.categories[i], nil
}

// Vocabulary returns a copy of the declared filter vocabulary.
func (s *Store) Vocabulary(_ context.Context) (catalog.FilterVocabulary, error) {
	// The vocabulary is fixed at load time and its slices are never written
	// again, so it needs no lock: the copy is what protects the caller.
	return catalog.FilterVocabulary{
		Brand:     append([]string(nil), s.vocabulary.Brand...),
		CPU:       append([]string(nil), s.vocabulary.CPU...),
		GPUSeries: append([]string(nil), s.vocabulary.GPUSeries...),
		RAM:       append([]string(nil), s.vocabulary.RAM...),
		Storage:   append([]string(nil), s.vocabulary.Storage...),
	}, nil
}

// CreateProduct checks the product against the rest of the catalogue, appends it
// and rewrites products.json before the new product becomes visible.
//
// The slug check happens under the same lock as the insert, so two concurrent
// creates with the same slug cannot both succeed. The category and vocabulary
// checks belong here rather than in the transport: they are properties of the
// whole catalogue, and the adapter is what owns it.
func (s *Store) CreateProduct(_ context.Context, product catalog.Product) (catalog.Product, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := product.Validate(); err != nil {
		// Unreachable from the HTTP path, which validates the body against the
		// same rules first; the schema detail stays out of the client's message.
		return catalog.Product{}, store.InvalidError{Reason: "the product does not match the catalogue contract"}
	}
	if _, exists := s.productIndex[product.Slug]; exists {
		return catalog.Product{}, store.ConflictError{Reason: fmt.Sprintf("slug %q already exists", product.Slug)}
	}
	if err := catalog.ValidateProductAgainst(product, s.categories, s.vocabulary); err != nil {
		return catalog.Product{}, store.InvalidError{Reason: err.Error()}
	}

	next := make([]catalog.Product, len(s.products)+1)
	copy(next, s.products)
	next[len(s.products)] = product
	if err := s.write(productsFile, next); err != nil {
		return catalog.Product{}, err
	}

	s.products = next
	s.productIndex[product.Slug] = len(next) - 1
	return product, nil
}

// CreateCategory appends a category and rewrites categories.json before the new
// category becomes visible. It answers ErrConflict when the slug is taken.
func (s *Store) CreateCategory(_ context.Context, category catalog.Category) (catalog.Category, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := category.Validate(); err != nil {
		return catalog.Category{}, store.InvalidError{Reason: "the category does not match the catalogue contract"}
	}
	if _, exists := s.categoryIndex[category.Slug]; exists {
		return catalog.Category{}, store.ConflictError{Reason: fmt.Sprintf("slug %q already exists", category.Slug)}
	}

	next := make([]catalog.Category, len(s.categories)+1)
	copy(next, s.categories)
	next[len(s.categories)] = category
	if err := s.write(categoriesFile, next); err != nil {
		return catalog.Category{}, err
	}

	s.categories = next
	s.categoryIndex[category.Slug] = len(next) - 1
	return category, nil
}

// UpdateProduct merges a partial update into the stored product and rewrites
// products.json before the change becomes visible.
//
// The merge happens under the write lock, so two concurrent updates read the
// latest value instead of each one applying its fields over a stale copy. The
// result is validated against the schema and the rest of the catalogue before
// the file is touched: a rejected update leaves both memory and disk as they
// were. The slug is the index key and never changes, so the index stays valid.
func (s *Store) UpdateProduct(_ context.Context, slug string, update catalog.UpdateProduct) (catalog.Product, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	i, ok := s.productIndex[slug]
	if !ok {
		return catalog.Product{}, store.ErrNotFound
	}

	updated := update.ApplyTo(s.products[i])
	if err := updated.Validate(); err != nil {
		// Unreachable from the HTTP path, which validates the body against the
		// same rules first; the schema detail stays out of the client's message.
		return catalog.Product{}, store.InvalidError{Reason: "the product does not match the catalogue contract"}
	}
	if err := catalog.ValidateProductAgainst(updated, s.categories, s.vocabulary); err != nil {
		return catalog.Product{}, store.InvalidError{Reason: err.Error()}
	}

	next := make([]catalog.Product, len(s.products))
	copy(next, s.products)
	next[i] = updated
	if err := s.write(productsFile, next); err != nil {
		return catalog.Product{}, err
	}

	s.products = next
	return updated, nil
}

// UpdateCategory merges a partial update into the stored category and rewrites
// categories.json before the change becomes visible. The merge runs under the
// write lock and the result is validated before the write, so a rejected update
// leaves the catalogue as it was. The slug never changes.
func (s *Store) UpdateCategory(_ context.Context, slug string, update catalog.UpdateCategory) (catalog.Category, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	i, ok := s.categoryIndex[slug]
	if !ok {
		return catalog.Category{}, store.ErrNotFound
	}

	updated := update.ApplyTo(s.categories[i])
	if err := updated.Validate(); err != nil {
		return catalog.Category{}, store.InvalidError{Reason: "the category does not match the catalogue contract"}
	}

	next := make([]catalog.Category, len(s.categories))
	copy(next, s.categories)
	next[i] = updated
	if err := s.write(categoriesFile, next); err != nil {
		return catalog.Category{}, err
	}

	s.categories = next
	return updated, nil
}

// DeleteProduct removes one product and rewrites products.json before the
// removal becomes visible. The index is rebuilt because every position after the
// removed one shifts; keeping the old map would make GetProduct return the wrong
// record. A failed write leaves the catalogue as it was.
func (s *Store) DeleteProduct(_ context.Context, slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	i, ok := s.productIndex[slug]
	if !ok {
		return store.ErrNotFound
	}

	next := make([]catalog.Product, 0, len(s.products)-1)
	next = append(next, s.products[:i]...)
	next = append(next, s.products[i+1:]...)
	if err := s.write(productsFile, next); err != nil {
		return err
	}
	s.products = next
	s.reindexProducts()
	return nil
}

// DeleteCategory removes one category and rewrites categories.json before the
// removal becomes visible. A category a product still points at is a conflict:
// deleting it would leave products.json referencing a category that no longer
// exists, and the loader rejects that catalogue on the next start. The client has
// to delete or move those products first.
func (s *Store) DeleteCategory(_ context.Context, slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	i, ok := s.categoryIndex[slug]
	if !ok {
		return store.ErrNotFound
	}
	referencing := 0
	for _, p := range s.products {
		if p.Category == slug {
			referencing++
		}
	}
	if referencing == 1 {
		return store.ConflictError{Reason: fmt.Sprintf("category %q still has 1 product", slug)}
	}
	if referencing > 1 {
		return store.ConflictError{Reason: fmt.Sprintf("category %q still has %d products", slug, referencing)}
	}

	next := make([]catalog.Category, 0, len(s.categories)-1)
	next = append(next, s.categories[:i]...)
	next = append(next, s.categories[i+1:]...)
	if err := s.write(categoriesFile, next); err != nil {
		return err
	}

	s.categories = next
	s.reindexCategories()
	return nil
}

// reindexProducts rebuilds the slug index after a removal shifts positions.
func (s *Store) reindexProducts() {
	s.productIndex = make(map[string]int, len(s.products))
	for i, p := range s.products {
		s.productIndex[p.Slug] = i
	}
}

// reindexCategories does the same for the category index.
func (s *Store) reindexCategories() {
	s.categoryIndex = make(map[string]int, len(s.categories))
	for i, c := range s.categories {
		s.categoryIndex[c.Slug] = i
	}
}

// write replaces one catalogue file atomically. The document goes to a temporary
// file in the same directory, because a rename is only atomic within one
// filesystem, is flushed to disk and then renamed over the original: a crash
// mid-write leaves the previous file intact and a reader never sees half an
// array. The data directory may be missing in a fresh checkout, so the first
// write creates it.
func (s *Store) write(name string, value any) error {
	document, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding %s: %w", name, err)
	}
	document = append(document, '\n')

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("creating the data directory: %w", err)
	}

	temp, err := os.CreateTemp(s.dir, "."+name+".tmp-*")
	if err != nil {
		return fmt.Errorf("creating a temporary file for %s: %w", name, err)
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath) // no-op once the rename below has succeeded

	if _, err := temp.Write(document); err != nil {
		temp.Close()
		return fmt.Errorf("writing %s: %w", name, err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("flushing %s: %w", name, err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", name, err)
	}
	if err := os.Rename(tempPath, filepath.Join(s.dir, name)); err != nil {
		return fmt.Errorf("replacing %s: %w", name, err)
	}
	return nil
}
