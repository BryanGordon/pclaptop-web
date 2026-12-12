// Package sanitystore reads the catalogue from Sanity's Content Lake.
//
// The dataset is public, so reads need no token: one GROQ query brings the
// products, the categories and the filter vocabulary back, and the answer stays
// in memory for a short TTL. The TTL is there because the Sanity project runs on
// the free plan: the storefront is static and reads the catalogue a handful of
// times per build, and the API must not turn every page view into a billed
// request.
//
// Writes stay in the Studio. The port still declares them for the JSON adapter
// (`PCL_API_CATALOGUE_SOURCE=json`), and this adapter rejects them instead of
// pretending; no HTTP route reaches them any more.
package sanitystore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/store"
)

// errReadOnly is returned by the write methods. It is never shown to a client:
// the catalogue has no write route, and the Studio is where records change.
var errReadOnly = errors.New("the catalogue is edited in the CMS, not through this adapter")

// maxResponseBytes caps what the adapter will read from Sanity. The catalogue is
// a few kilobytes; a megabyte of headroom still keeps a broken answer from
// exhausting memory.
const maxResponseBytes = 1 << 20

// query asks for everything the port serves in one round trip, projecting each
// document into the wire shape the API already uses. `select(defined(...))`
// keeps the projection engine from dereferencing a missing asset, so a product
// without an image comes back as null and the loader can name it.
const query = `{
  "products": *[_type == "product"] | order(_createdAt asc) {
    "slug": slug.current,
    model,
    "category": category->slug.current,
    price,
    specs,
    "image": select(defined(image.asset) => {
      "url": image.asset->url,
      "alt": image.alt,
      "width": image.asset->metadata.dimensions.width,
      "height": image.asset->metadata.dimensions.height
    }),
    tags,
    createdAt,
    onOffer,
    offerPrice
  },
  "categories": *[_type == "category"] | order(_createdAt asc) {
    "slug": slug.current,
    label,
    description,
    "image": select(defined(image.asset) => {
      "url": image.asset->url,
      "alt": image.alt,
      "width": image.asset->metadata.dimensions.width,
      "height": image.asset->metadata.dimensions.height
    })
  },
  "vocabulary": *[_id == "filterVocabulary"][0]{
    brand, cpu, gpuSeries, ram, storage
  }
}`

// defaultAPIVersion pins the Content Lake behaviour. A dated version is what
// Sanity asks for: `v1` would silently follow whatever they ship next.
const defaultAPIVersion = "2024-10-01"

// defaultCacheTTL is how long one answer is reused. A minute keeps the free plan
// comfortable while the client still sees an edit after a refresh.
const defaultCacheTTL = time.Minute

// Config is what the adapter needs to reach one dataset. ProjectID and Dataset
// have no defaults here: cmd/api resolves them from the environment.
type Config struct {
	ProjectID  string
	Dataset    string
	APIVersion string
	// Token is optional. The production dataset is public, so reads work
	// without it; when it is set (a private dataset, or a rate-limited one) it
	// travels as a bearer token.
	Token    string
	CacheTTL time.Duration
	Logger   *slog.Logger
	// HTTPClient is optional; the default has a timeout so a hung request cannot
	// hold a build forever.
	HTTPClient *http.Client
}

// Store is the Sanity-backed adapter. It satisfies store.Store.
type Store struct {
	cfg    Config
	client *http.Client
	log    *slog.Logger

	mu         sync.Mutex
	loaded     bool
	fetchedAt  time.Time
	products   []catalog.Product
	categories []catalog.Category
	vocabulary catalog.FilterVocabulary
}

// New builds the adapter without touching the network. Call Load to fill it.
func New(cfg Config) *Store {
	if cfg.APIVersion == "" {
		cfg.APIVersion = defaultAPIVersion
	}
	if cfg.CacheTTL == 0 {
		cfg.CacheTTL = defaultCacheTTL
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &Store{cfg: cfg, client: client, log: cfg.Logger}
}

// Load fetches the catalogue and fails when Sanity cannot answer. The process
// stops instead of starting blind, exactly like the JSON loader does: a
// storefront built against an empty catalogue is worse than a clear error.
func (s *Store) Load(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refresh(ctx)
}

// FlushCache drops the cached catalogue so the next read asks Sanity again. The
// publish webhook calls it before purging the page cache: a page regenerated
// from a stale copy would be cached for another day with a fresh timestamp, and
// nobody would notice. Reads that arrive during the flush simply refetch.
func (s *Store) FlushCache() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loaded = false
}

// ListProducts filters and orders the cached catalogue with the exact rules the
// port documents, so the HTTP layer cannot tell which adapter answered.
func (s *Store) ListProducts(ctx context.Context, filter store.ProductFilter) ([]catalog.Product, error) {
	if err := s.ensureFresh(ctx); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]catalog.Product, 0, len(s.products))
	for _, p := range s.products {
		if !store.MatchProduct(p, filter) {
			continue
		}
		out = append(out, p)
	}
	store.SortProducts(out, filter.Sort)
	return out, nil
}

// GetProduct returns one product by slug, or store.ErrNotFound. It is part of
// the port even though no route asks for a single record today.
func (s *Store) GetProduct(ctx context.Context, slug string) (catalog.Product, error) {
	if err := s.ensureFresh(ctx); err != nil {
		return catalog.Product{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, p := range s.products {
		if p.Slug == slug {
			return p, nil
		}
	}
	return catalog.Product{}, store.ErrNotFound
}

// ListCategories returns every category in the order Sanity stores it.
func (s *Store) ListCategories(ctx context.Context) ([]catalog.Category, error) {
	if err := s.ensureFresh(ctx); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]catalog.Category, len(s.categories))
	copy(out, s.categories)
	return out, nil
}

// GetCategory returns one category by slug, or store.ErrNotFound.
func (s *Store) GetCategory(ctx context.Context, slug string) (catalog.Category, error) {
	if err := s.ensureFresh(ctx); err != nil {
		return catalog.Category{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, c := range s.categories {
		if c.Slug == slug {
			return c, nil
		}
	}
	return catalog.Category{}, store.ErrNotFound
}

// Vocabulary returns the filter vocabulary the Studio declares.
func (s *Store) Vocabulary(ctx context.Context) (catalog.FilterVocabulary, error) {
	if err := s.ensureFresh(ctx); err != nil {
		return catalog.FilterVocabulary{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.vocabulary, nil
}

// CreateProduct, CreateCategory, UpdateProduct, UpdateCategory, DeleteProduct
// and DeleteCategory are part of store.Store because the JSON adapter still
// implements the full port. This adapter refuses them: the catalogue is edited
// in the Studio, and no HTTP route calls these methods.
func (s *Store) CreateProduct(context.Context, catalog.Product) (catalog.Product, error) {
	return catalog.Product{}, errReadOnly
}

func (s *Store) CreateCategory(context.Context, catalog.Category) (catalog.Category, error) {
	return catalog.Category{}, errReadOnly
}

func (s *Store) UpdateProduct(context.Context, string, catalog.UpdateProduct) (catalog.Product, error) {
	return catalog.Product{}, errReadOnly
}

func (s *Store) UpdateCategory(context.Context, string, catalog.UpdateCategory) (catalog.Category, error) {
	return catalog.Category{}, errReadOnly
}

func (s *Store) DeleteProduct(context.Context, string) error { return errReadOnly }

func (s *Store) DeleteCategory(context.Context, string) error { return errReadOnly }

// ensureFresh refreshes the cache when the TTL expired. A failed refresh with a
// warm cache serves the previous answer: the client keeps seeing the catalogue
// while Sanity hiccups, and the operator sees the reason once per attempt.
func (s *Store) ensureFresh(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.loaded && s.cfg.CacheTTL > 0 && time.Since(s.fetchedAt) < s.cfg.CacheTTL {
		return nil
	}
	if err := s.refresh(ctx); err != nil {
		if s.loaded {
			s.log.Warn("catalogue refresh failed; serving the cached copy", "error", err)
			return nil
		}
		return err
	}
	return nil
}

// refresh performs the round trip and replaces the cache. It must be called with
// s.mu held.
func (s *Store) refresh(ctx context.Context) error {
	payload, err := s.fetch(ctx)
	if err != nil {
		return err
	}

	vocabulary := catalog.FilterVocabulary{}
	if payload.Vocabulary != nil {
		vocabulary = *payload.Vocabulary
	}
	if err := vocabulary.Validate(); err != nil {
		s.log.Warn("ignoring the filter vocabulary: it breaks its own contract", "error", err)
		vocabulary = catalog.FilterVocabulary{}
	}

	categories := make([]catalog.Category, 0, len(payload.Categories))
	seenCategories := make(map[string]struct{}, len(payload.Categories))
	for _, c := range payload.Categories {
		if err := c.Validate(); err != nil {
			// A document the Studio shows as invalid must not stop the demo: it
			// is named in the log and skipped, and the client fixes it in the CMS.
			s.log.Warn("skipping category: it does not match the contract", "slug", c.Slug, "error", err)
			continue
		}
		if _, exists := seenCategories[c.Slug]; exists {
			s.log.Warn("skipping category: duplicated slug", "slug", c.Slug)
			continue
		}
		seenCategories[c.Slug] = struct{}{}
		categories = append(categories, c)
	}

	products := make([]catalog.Product, 0, len(payload.Products))
	seenProducts := make(map[string]struct{}, len(payload.Products))
	for _, p := range payload.Products {
		if err := p.Validate(); err != nil {
			s.log.Warn("skipping product: it does not match the contract", "slug", p.Slug, "error", err)
			continue
		}
		if _, exists := seenProducts[p.Slug]; exists {
			s.log.Warn("skipping product: duplicated slug", "slug", p.Slug)
			continue
		}
		seenProducts[p.Slug] = struct{}{}
		if err := catalog.ValidateProductAgainst(p, categories, vocabulary); err != nil {
			// The shape is fine but the links are not. The product is kept so
			// the catalogue still shows it, and the log names what to fix.
			s.log.Warn("product breaks a catalogue rule", "slug", p.Slug, "error", err)
		}
		products = append(products, p)
	}

	s.products = products
	s.categories = categories
	s.vocabulary = vocabulary
	first := !s.loaded
	s.loaded = true
	s.fetchedAt = time.Now()

	if first {
		s.log.Info("catalogue loaded from Sanity",
			"project", s.cfg.ProjectID,
			"dataset", s.cfg.Dataset,
			"products", len(products),
			"categories", len(categories),
		)
	} else {
		s.log.Debug("catalogue refreshed from Sanity",
			"products", len(products),
			"categories", len(categories),
		)
	}
	return nil
}

// cataloguePayload is the shape of the query result.
type cataloguePayload struct {
	Products   []catalog.Product         `json:"products"`
	Categories []catalog.Category        `json:"categories"`
	Vocabulary *catalog.FilterVocabulary `json:"vocabulary"`
}

// fetch runs the GROQ query against the Content Lake and decodes the result.
//
// `perspective=published` is not decorative: before Content Lake v2025-02-19 the
// default perspective is `raw`, which returns the draft of a document next to the
// published one. The first time the client saves a change in the Studio, a draft
// with the same slug would arrive as a second product and the loader would have
// to drop one of them. The delivery layer decides what is visible, so it asks for
// the published view explicitly instead of trusting a version default.
func (s *Store) fetch(ctx context.Context) (cataloguePayload, error) {
	endpoint := fmt.Sprintf(
		"https://%s.api.sanity.io/v%s/data/query/%s",
		s.cfg.ProjectID, s.cfg.APIVersion, s.cfg.Dataset,
	)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?query="+url.QueryEscape(query)+"&perspective=published", nil)
	if err != nil {
		return cataloguePayload{}, fmt.Errorf("building the Sanity request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	if s.cfg.Token != "" {
		request.Header.Set("Authorization", "Bearer "+s.cfg.Token)
	}

	response, err := s.client.Do(request)
	if err != nil {
		return cataloguePayload{}, fmt.Errorf("querying Sanity: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return cataloguePayload{}, fmt.Errorf("reading the Sanity answer: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		return cataloguePayload{}, fmt.Errorf("Sanity answered %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}

	var envelope struct {
		Result cataloguePayload `json:"result"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return cataloguePayload{}, fmt.Errorf("decoding the Sanity answer: %w", err)
	}
	return envelope.Result, nil
}
