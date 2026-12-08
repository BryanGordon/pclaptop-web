// Package store is the port the API reads the catalogue through.
//
// The HTTP layer only ever talks to this interface. Today an adapter reads JSON
// files from disk; the day the catalogue moves to Supabase or a CMS, a second
// adapter implements the same methods and cmd/api picks it — handlers,
// envelopes, contracts and the front-end stay untouched.
//
// Every method takes a context.Context and returns an error because a remote
// source (a database, an HTTP API) can be slow or fail, even though a local
// file read practically never does. The port is already shaped for that day.
package store

import (
	"context"
	"errors"
	"time"

	"pclaptop/api/internal/catalog"
)

// ErrNotFound reports that a lookup matched nothing. Adapters must return it
// (wrapped or not) so the HTTP layer can answer 404 without inspecting strings.
var ErrNotFound = errors.New("not found")

// ErrConflict reports that a write conflicts with the catalogue's current state:
// a create would duplicate a record the store already has, or a delete would
// leave another record pointing at what it removes. The adapter decides what its
// key is (the slug here), so two concurrent creates cannot both succeed and a
// category cannot disappear from under its products.
var ErrConflict = errors.New("conflict")

// ErrInvalid reports that a create breaks a catalogue rule that needs the rest
// of the catalogue to check: a product pointing at a category that does not
// exist, or a tag value the vocabulary does not declare. Shape errors live in
// the domain, this one belongs to the store because it depends on its contents.
var ErrInvalid = errors.New("invalid")

// ConflictError and InvalidError carry the reason a write was rejected. They
// unwrap to their sentinel, so errors.Is keeps classifying while err.Error()
// stays one sentence.
//
// The InvalidError reason is meant for the client: it names the offending field
// and value. The ConflictError reason names the slug that is taken, which is
// operator detail; the transport logs it and answers with a fixed sentence.
type ConflictError struct {
	Reason string
}

func (e ConflictError) Error() string { return e.Reason }
func (e ConflictError) Unwrap() error { return ErrConflict }

type InvalidError struct {
	Reason string
}

func (e InvalidError) Error() string { return e.Reason }
func (e InvalidError) Unwrap() error { return ErrInvalid }

// ProductSort names the order in which ListProducts returns the catalogue.
// The empty value keeps the store's natural order, so callers that do not ask
// for a sort keep the previous behaviour.
type ProductSort string

const (
	// SortDefault keeps the store's natural order.
	SortDefault ProductSort = ""
	// SortName orders by model, case-insensitively, then by slug.
	SortName ProductSort = "name"
	// SortRecent orders by creation date, newest first, then by name.
	SortRecent ProductSort = "recent"
)

// ProductFilter narrows a product list. The zero value means "every product",
// so new filters can be added later without changing existing callers.
//
// Semantics: every populated field must match (AND), and a slice accepts any of
// its values (OR). An empty slice or a nil pointer is not a constraint.
type ProductFilter struct {
	// Category limits the list to one category slug. Empty means all of them.
	Category string

	// Tag facets. A product matches when its value is one of the selected ones;
	// a product without the facet never matches a populated filter.
	Brands    []string
	CPUs      []string
	GPUSeries []string
	RAM       []string
	Storage   []string // matches when any of the product's disks is selected

	// Offer matches the editorial flag; nil means either value.
	Offer *bool

	// CreatedAfter and CreatedBefore bound the creation date. The HTTP layer
	// computes them from the "new" filter so the adapter needs no clock.
	CreatedAfter  *time.Time
	CreatedBefore *time.Time

	// PriceMin and PriceMax bound price.amount in major units.
	PriceMin *float64
	PriceMax *float64

	// Sort orders the matching products. The zero value keeps the store's
	// natural order; the adapter applies the same order after filtering.
	Sort ProductSort
}

// Store is the catalogue source of truth as seen by the application.
type Store interface {
	// ListProducts returns the products matching filter, ordered by
	// filter.Sort (or in the store's stable order when it is empty).
	ListProducts(ctx context.Context, filter ProductFilter) ([]catalog.Product, error)
	// GetProduct returns one product by slug, or ErrNotFound.
	GetProduct(ctx context.Context, slug string) (catalog.Product, error)
	// ListCategories returns every category, in a stable order.
	ListCategories(ctx context.Context) ([]catalog.Category, error)
	// GetCategory returns one category by slug, or ErrNotFound.
	GetCategory(ctx context.Context, slug string) (catalog.Category, error)
	// Vocabulary returns the values the tag facets accept. It is catalogue
	// metadata, so a remote source can own it exactly like the products.
	Vocabulary(ctx context.Context) (catalog.FilterVocabulary, error)

	// CreateProduct stores a product that already carries its creation date and
	// returns it as stored. It returns ErrConflict when the slug is taken and
	// ErrInvalid (wrapped, with a message fit for a client) when the category or
	// a tag is not declared. The record must be durable before it becomes
	// visible: a failed write leaves the catalogue as it was.
	CreateProduct(ctx context.Context, product catalog.Product) (catalog.Product, error)
	// CreateCategory stores a category and returns it as stored. It returns
	// ErrConflict when the slug is taken.
	CreateCategory(ctx context.Context, category catalog.Category) (catalog.Category, error)

	// UpdateProduct applies a partial update to one product and returns it as
	// stored. The merge happens under the same lock as the write, so two
	// concurrent updates cannot overwrite each other's fields. It returns
	// ErrNotFound when the slug does not exist and ErrInvalid (wrapped, with a
	// message fit for a client) when the result would break a catalogue rule.
	// The slug, the creation date and the price currency never change. A failed
	// write leaves the catalogue as it was.
	UpdateProduct(ctx context.Context, slug string, update catalog.UpdateProduct) (catalog.Product, error)
	// UpdateCategory applies a partial update to one category and returns it as
	// stored. It returns ErrNotFound when the slug does not exist and ErrInvalid
	// when the result would break the category contract. The slug never changes.
	UpdateCategory(ctx context.Context, slug string, update catalog.UpdateCategory) (catalog.Category, error)

	// DeleteProduct removes one product by slug and rewrites products.json
	// before the removal becomes visible. It returns ErrNotFound when the slug
	// does not exist. A failed write leaves the catalogue as it was.
	DeleteProduct(ctx context.Context, slug string) error
	// DeleteCategory removes one category by slug and rewrites categories.json
	// before the removal becomes visible. It returns ErrNotFound when the slug
	// does not exist and ErrConflict (wrapped, with an operator-facing reason)
	// when a product still points at it: removing it would leave products.json
	// referencing a category that no longer exists, and the loader rejects that
	// catalogue on the next start. The caller has to delete or move those
	// products first.
	DeleteCategory(ctx context.Context, slug string) error
}
