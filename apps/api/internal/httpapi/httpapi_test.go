package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/store"
)

const testOrigin = "http://localhost:4321"

// fakeStore gives the transport tests full control: canned data, injected
// errors and a panicking path for the recovery middleware.
type fakeStore struct {
	products   []catalog.Product
	categories []catalog.Category
	vocabulary catalog.FilterVocabulary

	listErr       error
	getErr        error
	vocabularyErr error
	createErr     error
	updateErr     error
	deleteErr     error
	panicNow      bool
	lastFilter    store.ProductFilter
	lastProduct   catalog.Product
	lastCategory  catalog.Category
	lastUpdate    catalog.UpdateProduct
}

func (f *fakeStore) ListProducts(_ context.Context, filter store.ProductFilter) ([]catalog.Product, error) {
	f.lastFilter = filter
	if f.panicNow {
		panic("boom")
	}
	if f.listErr != nil {
		return nil, f.listErr
	}
	out := make([]catalog.Product, 0, len(f.products))
	for _, p := range f.products {
		if filter.Category != "" && p.Category != filter.Category {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

func (f *fakeStore) GetProduct(_ context.Context, slug string) (catalog.Product, error) {
	if f.panicNow {
		panic("boom")
	}
	if f.getErr != nil {
		return catalog.Product{}, f.getErr
	}
	for _, p := range f.products {
		if p.Slug == slug {
			return p, nil
		}
	}
	return catalog.Product{}, store.ErrNotFound
}

func (f *fakeStore) ListCategories(_ context.Context) ([]catalog.Category, error) {
	if f.panicNow {
		panic("boom")
	}
	if f.listErr != nil {
		return nil, f.listErr
	}
	out := make([]catalog.Category, len(f.categories))
	copy(out, f.categories)
	return out, nil
}

func (f *fakeStore) GetCategory(_ context.Context, slug string) (catalog.Category, error) {
	if f.panicNow {
		panic("boom")
	}
	if f.getErr != nil {
		return catalog.Category{}, f.getErr
	}
	for _, c := range f.categories {
		if c.Slug == slug {
			return c, nil
		}
	}
	return catalog.Category{}, store.ErrNotFound
}

func (f *fakeStore) Vocabulary(_ context.Context) (catalog.FilterVocabulary, error) {
	if f.vocabularyErr != nil {
		return catalog.FilterVocabulary{}, f.vocabularyErr
	}
	return f.vocabulary, nil
}

func (f *fakeStore) CreateProduct(_ context.Context, product catalog.Product) (catalog.Product, error) {
	if f.panicNow {
		panic("boom")
	}
	if f.createErr != nil {
		return catalog.Product{}, f.createErr
	}
	f.lastProduct = product
	f.products = append(f.products, product)
	return product, nil
}

func (f *fakeStore) CreateCategory(_ context.Context, category catalog.Category) (catalog.Category, error) {
	if f.panicNow {
		panic("boom")
	}
	if f.createErr != nil {
		return catalog.Category{}, f.createErr
	}
	f.lastCategory = category
	f.categories = append(f.categories, category)
	return category, nil
}

func (f *fakeStore) UpdateProduct(_ context.Context, slug string, update catalog.UpdateProduct) (catalog.Product, error) {
	if f.panicNow {
		panic("boom")
	}
	if f.updateErr != nil {
		return catalog.Product{}, f.updateErr
	}
	for i, p := range f.products {
		if p.Slug == slug {
			f.lastUpdate = update
			f.products[i] = update.ApplyTo(p)
			return f.products[i], nil
		}
	}
	return catalog.Product{}, store.ErrNotFound
}

func (f *fakeStore) UpdateCategory(_ context.Context, slug string, update catalog.UpdateCategory) (catalog.Category, error) {
	if f.panicNow {
		panic("boom")
	}
	if f.updateErr != nil {
		return catalog.Category{}, f.updateErr
	}
	for i, c := range f.categories {
		if c.Slug == slug {
			f.categories[i] = update.ApplyTo(c)
			return f.categories[i], nil
		}
	}
	return catalog.Category{}, store.ErrNotFound
}

func (f *fakeStore) DeleteProduct(_ context.Context, slug string) error {
	if f.panicNow {
		panic("boom")
	}
	if f.deleteErr != nil {
		return f.deleteErr
	}
	for i, p := range f.products {
		if p.Slug == slug {
			f.products = append(f.products[:i], f.products[i+1:]...)
			return nil
		}
	}
	return store.ErrNotFound
}

func (f *fakeStore) DeleteCategory(_ context.Context, slug string) error {
	if f.panicNow {
		panic("boom")
	}
	if f.deleteErr != nil {
		return f.deleteErr
	}
	i := -1
	for j, c := range f.categories {
		if c.Slug == slug {
			i = j
			break
		}
	}
	if i < 0 {
		return store.ErrNotFound
	}
	for _, p := range f.products {
		if p.Category == slug {
			return store.ConflictError{Reason: "category " + slug + " still has products"}
		}
	}
	f.categories = append(f.categories[:i], f.categories[i+1:]...)
	return nil
}

func seededStore() *fakeStore {
	return &fakeStore{
		products: []catalog.Product{
			{
				Slug:     "asus-tuf-a15",
				Model:    "Asus TUF A15",
				Category: "equipos",
				Price:    catalog.Price{Amount: 1450, Currency: "USD"},
				Specs:    []string{"AMD Ryzen 7 7435HS"},
				Image:    catalog.Image{URL: "/media/pcs/tuf.webp", Alt: "Laptop Asus TUF A15"},
			},
			{
				Slug:     "lg-ultragear-24",
				Model:    "LG UltraGear 24",
				Category: "monitores",
				Price:    catalog.Price{Amount: 210, Currency: "USD"},
				Specs:    []string{"144Hz"},
				Image:    catalog.Image{URL: "/media/monitores/lg.webp", Alt: "Monitor LG"},
			},
		},
		categories: []catalog.Category{
			{Slug: "equipos", Label: "Equipos"},
			{Slug: "monitores", Label: "Monitores"},
		},
	}
}

func newTestHandler(st store.Store) http.Handler {
	return New(st, Config{
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		AllowedOrigins: []string{testOrigin},
	})
}

func do(t *testing.T, h http.Handler, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding body %q: %v", rec.Body.String(), err)
	}
	return out
}

type productList struct {
	Data []catalog.Product `json:"data"`
	Meta struct {
		Count int `json:"count"`
	} `json:"meta"`
}

type productItem struct {
	Data catalog.Product `json:"data"`
}

type categoryList struct {
	Data []catalog.Category `json:"data"`
	Meta struct {
		Count int `json:"count"`
	} `json:"meta"`
}

type categoryItem struct {
	Data catalog.Category `json:"data"`
}

type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func TestHealth(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodGet, "/healthz", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("unexpected content type %q", ct)
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding health body: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("unexpected health status %q", body.Status)
	}
}

func TestListProducts(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodGet, "/api/v1/products", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeBody[productList](t, rec)
	if body.Meta.Count != 2 || len(body.Data) != 2 {
		t.Fatalf("expected 2 products, got %d", len(body.Data))
	}
	if body.Data[0].Slug != "asus-tuf-a15" || body.Data[0].Price.Amount != 1450 {
		t.Fatalf("unexpected payload: %+v", body.Data[0])
	}
}

func TestListProductsFiltersByCategory(t *testing.T) {
	st := seededStore()
	rec := do(t, newTestHandler(st), http.MethodGet, "/api/v1/products?category=monitores", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if st.lastFilter.Category != "monitores" {
		t.Fatalf("handler did not forward the filter, got %+v", st.lastFilter)
	}
	body := decodeBody[productList](t, rec)
	if len(body.Data) != 1 || body.Data[0].Slug != "lg-ultragear-24" {
		t.Fatalf("unexpected filtered payload: %+v", body.Data)
	}
}

func TestListProductsWithNoDataSerialisesAnEmptyArray(t *testing.T) {
	rec := do(t, newTestHandler(&fakeStore{}), http.MethodGet, "/api/v1/products", nil)
	if !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Fatalf("expected an empty array, not null: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"count":0`) {
		t.Fatalf("expected count 0: %s", rec.Body.String())
	}
}

func TestGetProduct(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodGet, "/api/v1/products/lg-ultragear-24", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := decodeBody[productItem](t, rec)
	if body.Data.Slug != "lg-ultragear-24" {
		t.Fatalf("unexpected product: %+v", body.Data)
	}
}

func TestGetProductNotFound(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodGet, "/api/v1/products/nope", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	body := decodeBody[errorEnvelope](t, rec)
	if body.Error.Code != "not_found" {
		t.Fatalf("expected code not_found, got %+v", body.Error)
	}
	if !strings.Contains(body.Error.Message, "nope") {
		t.Fatalf("expected the message to name the slug, got %q", body.Error.Message)
	}
}

func TestListCategories(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodGet, "/api/v1/categories", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := decodeBody[categoryList](t, rec)
	if body.Meta.Count != 2 || len(body.Data) != 2 {
		t.Fatalf("expected 2 categories, got %d", len(body.Data))
	}
}

func TestGetCategoryNotFound(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodGet, "/api/v1/categories/nope", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	if body := decodeBody[errorEnvelope](t, rec); body.Error.Code != "not_found" {
		t.Fatalf("expected code not_found, got %+v", body.Error)
	}
}

func TestStoreFailureIsA500Envelope(t *testing.T) {
	st := seededStore()
	st.listErr = errors.New("database exploded")
	rec := do(t, newTestHandler(st), http.MethodGet, "/api/v1/products", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	body := decodeBody[errorEnvelope](t, rec)
	if body.Error.Code != "internal" {
		t.Fatalf("expected code internal, got %+v", body.Error)
	}
	if strings.Contains(body.Error.Message, "database exploded") {
		t.Fatalf("the internal message leaked to the client: %q", body.Error.Message)
	}
}

func TestPanicBecomesA500Envelope(t *testing.T) {
	st := seededStore()
	st.panicNow = true
	rec := do(t, newTestHandler(st), http.MethodGet, "/api/v1/products", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if body := decodeBody[errorEnvelope](t, rec); body.Error.Code != "internal" {
		t.Fatalf("expected code internal, got %+v", body.Error)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	t.Run("collection names both verbs", func(t *testing.T) {
		rec := do(t, newTestHandler(seededStore()), http.MethodPut, "/api/v1/products", nil)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405, got %d", rec.Code)
		}
		body := decodeBody[errorEnvelope](t, rec)
		if body.Error.Code != "method_not_allowed" {
			t.Fatalf("expected code method_not_allowed, got %+v", body.Error)
		}
		if got := rec.Header().Get("Allow"); got != "GET, POST" {
			t.Fatalf("expected an Allow: GET, POST header, got %q", got)
		}
	})

	t.Run("item reads, updates and deletes", func(t *testing.T) {
		rec := do(t, newTestHandler(seededStore()), http.MethodPut, "/api/v1/products/asus-tuf-a15", nil)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405, got %d", rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != "GET, PATCH, DELETE" {
			t.Fatalf("expected an Allow: GET, PATCH, DELETE header, got %q", got)
		}
	})

	t.Run("collection does not delete", func(t *testing.T) {
		rec := do(t, newTestHandler(seededStore()), http.MethodDelete, "/api/v1/products", nil)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405, got %d", rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != "GET, POST" {
			t.Fatalf("expected an Allow: GET, POST header, got %q", got)
		}
	})
}

func TestUnknownRouteIsA404Envelope(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodGet, "/api/v1/nope", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	if body := decodeBody[errorEnvelope](t, rec); body.Error.Code != "not_found" {
		t.Fatalf("expected code not_found, got %+v", body.Error)
	}
}

func TestCORSAllowsConfiguredOrigin(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodGet, "/api/v1/products", map[string]string{"Origin": testOrigin})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Fatalf("expected the configured origin, got %q", got)
	}
	if got := rec.Header().Get("Vary"); !strings.Contains(got, "Origin") {
		t.Fatalf("expected Vary: Origin, got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("expected credentials on an explicit origin, got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") {
		t.Fatalf("expected Authorization in allow-headers, got %q", got)
	}
}

func TestCORSWildcardDoesNotAllowCredentials(t *testing.T) {
	handler := withCORS(
		[]string{"*"},
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
	)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/products", nil)
	req.Header.Set("Origin", testOrigin)
	handler.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("expected the wildcard origin, got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Fatalf("a wildcard must not allow credentials, got %q", got)
	}
}

// TestCORSNormalizesConfiguredOrigins pins the single normalization point: the
// configured list arrives as written and withCORS trims it.
func TestCORSNormalizesConfiguredOrigins(t *testing.T) {
	handler := withCORS(
		[]string{"  https://pclaptop.example  ", "   "},
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
	)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/products", nil)
	req.Header.Set("Origin", "https://pclaptop.example")
	handler.ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://pclaptop.example" {
		t.Fatalf("expected the trimmed configured origin, got %q", got)
	}
}

func TestCORSRejectsUnknownOrigin(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodGet, "/api/v1/products", map[string]string{"Origin": "http://evil.example"})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected no allow-origin header, got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Fatalf("expected no credentials for an unknown origin, got %q", got)
	}
}

func TestCORSPreflight(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodOptions, "/api/v1/products", map[string]string{
		"Origin":                        testOrigin,
		"Access-Control-Request-Method": "GET",
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, "GET") || !strings.Contains(got, "POST") || !strings.Contains(got, "PATCH") || !strings.Contains(got, "DELETE") {
		t.Fatalf("expected GET, POST, PATCH and DELETE in allow-methods, got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Fatalf("expected the configured origin, got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("expected credentials on preflight, got %q", got)
	}
}

func TestCORSHeadersArePresentOnErrors(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodPut, "/api/v1/products", map[string]string{"Origin": testOrigin})
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Fatalf("expected CORS headers on errors too, got %q", got)
	}
}

func TestQueryAllowsTheDeclaredCategoryFilter(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodGet, "/api/v1/products?category=monitores", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := decodeBody[listResponse[catalog.Product]](t, rec)
	if body.Meta.Count != 1 || body.Data[0].Category != "monitores" {
		t.Fatalf("expected only the monitors, got %+v", body)
	}
}

func TestQueryAllowsAValidSlugWithNoMatches(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodGet, "/api/v1/products?category=teclados", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := decodeBody[listResponse[catalog.Product]](t, rec)
	if body.Meta.Count != 0 || len(body.Data) != 0 {
		t.Fatalf("expected an empty list, got %+v", body)
	}
}

// TestQueryRejects pins the query contract: anything the endpoint does not
// declare is a client error instead of a silently unfiltered collection.
func TestQueryRejects(t *testing.T) {
	cases := map[string]string{
		"unknown parameter":     "/api/v1/products?categroy=monitores",
		"empty value":           "/api/v1/products?category=",
		"invalid slug":          "/api/v1/products?category=Tarjetas%20Gr%C3%A1ficas",
		"repeated parameter":    "/api/v1/products?category=equipos&category=monitores",
		"categories with query": "/api/v1/categories?x=y",
	}
	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			assertInvalidQuery(t, do(t, newTestHandler(seededStore()), http.MethodGet, target, nil))
		})
	}
}

// TestQueryTreatsAnEmptyQueryAsNoQuery pins the rule clients cannot be trusted
// to preserve: a trailing "?" is the same URL as no query (RFC 3986), so it must
// produce the same answer.
func TestQueryTreatsAnEmptyQueryAsNoQuery(t *testing.T) {
	for _, target := range []string{"/api/v1/products?", "/api/v1/categories?"} {
		rec := do(t, newTestHandler(seededStore()), http.MethodGet, target, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", target, rec.Code)
		}
	}
}

// TestQueryForwardsEveryFilterToTheStore pins the translation from the URL to
// the port: the transport validates and hands the store a typed filter.
func TestQueryForwardsEveryFilterToTheStore(t *testing.T) {
	st := seededStore()
	target := "/api/v1/products?category=equipos&brand=asus&brand=hp&cpu=intel" +
		"&gpuSeries=50&ram=16&storage=1tb&priceMin=500&priceMax=2000&offer=true&new=false&sort=name"
	rec := do(t, newTestHandler(st), http.MethodGet, target, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	f := st.lastFilter
	if f.Category != "equipos" {
		t.Fatalf("category not forwarded: %+v", f)
	}
	if len(f.Brands) != 2 || f.Brands[0] != "asus" || f.Brands[1] != "hp" {
		t.Fatalf("brands not forwarded: %+v", f.Brands)
	}
	if len(f.CPUs) != 1 || f.CPUs[0] != "intel" {
		t.Fatalf("cpu not forwarded: %+v", f.CPUs)
	}
	if len(f.GPUSeries) != 1 || f.GPUSeries[0] != "50" {
		t.Fatalf("gpuSeries not forwarded: %+v", f.GPUSeries)
	}
	if len(f.RAM) != 1 || f.RAM[0] != "16" {
		t.Fatalf("ram not forwarded: %+v", f.RAM)
	}
	if len(f.Storage) != 1 || f.Storage[0] != "1tb" {
		t.Fatalf("storage not forwarded: %+v", f.Storage)
	}
	if f.PriceMin == nil || *f.PriceMin != 500 || f.PriceMax == nil || *f.PriceMax != 2000 {
		t.Fatalf("price range not forwarded: %+v", f)
	}
	if f.Offer == nil || !*f.Offer {
		t.Fatalf("offer flag not forwarded: %+v", f.Offer)
	}
	if f.CreatedBefore == nil {
		t.Fatalf("new=false must bound the creation date: %+v", f)
	}
	if f.CreatedAfter != nil {
		t.Fatalf("new=false must not set the lower bound: %+v", f.CreatedAfter)
	}
	if f.Sort != store.SortName {
		t.Fatalf("sort not forwarded: %+v", f.Sort)
	}
}

func TestQueryAcceptsSortValues(t *testing.T) {
	cases := map[string]store.ProductSort{
		"name":   store.SortName,
		"recent": store.SortRecent,
	}
	for raw, want := range cases {
		t.Run(raw, func(t *testing.T) {
			st := seededStore()
			rec := do(t, newTestHandler(st), http.MethodGet, "/api/v1/products?sort="+raw, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}
			if st.lastFilter.Sort != want {
				t.Fatalf("expected sort %q, got %q", want, st.lastFilter.Sort)
			}
		})
	}
}

func TestQueryUsesTheClockForNewProducts(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	st := seededStore()
	h := New(st, Config{
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		AllowedOrigins: []string{testOrigin},
		Now:            func() time.Time { return now },
	})
	rec := do(t, h, http.MethodGet, "/api/v1/products?new=true", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	want := now.Add(-newWindow)
	if st.lastFilter.CreatedAfter == nil || !st.lastFilter.CreatedAfter.Equal(want) {
		t.Fatalf("expected the cutoff %s, got %+v", want, st.lastFilter.CreatedAfter)
	}
}

func TestQueryChecksTheCatalogueVocabulary(t *testing.T) {
	t.Run("accepts a declared value", func(t *testing.T) {
		st := seededStore()
		st.vocabulary = catalog.FilterVocabulary{Brand: []string{"asus"}}
		rec := do(t, newTestHandler(st), http.MethodGet, "/api/v1/products?brand=asus", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("rejects an undeclared value", func(t *testing.T) {
		st := seededStore()
		st.vocabulary = catalog.FilterVocabulary{Brand: []string{"asus"}}
		rec := do(t, newTestHandler(st), http.MethodGet, "/api/v1/products?brand=lenovo", nil)
		assertInvalidQuery(t, rec)
		if !strings.Contains(rec.Body.String(), `brand \"lenovo\" is not a declared value`) {
			t.Fatalf("unexpected message: %s", rec.Body.String())
		}
	})

	t.Run("rejects an undeclared storage value", func(t *testing.T) {
		st := seededStore()
		st.vocabulary = catalog.FilterVocabulary{Storage: []string{"1tb"}}
		rec := do(t, newTestHandler(st), http.MethodGet, "/api/v1/products?storage=2tb", nil)
		assertInvalidQuery(t, rec)
	})
}

func TestQueryRejectsInvalidFilterValues(t *testing.T) {
	cases := map[string]string{
		"tag value is not a slug":  "/api/v1/products?brand=Asus",
		"ram with units":           "/api/v1/products?ram=16%20GB",
		"price is not a number":    "/api/v1/products?priceMin=abc",
		"negative price":           "/api/v1/products?priceMin=-1",
		"range is inverted":        "/api/v1/products?priceMin=2000&priceMax=1000",
		"offer is not a flag":      "/api/v1/products?offer=yes",
		"new is not a flag":        "/api/v1/products?new=1",
		"unknown sort":             "/api/v1/products?sort=price",
		"empty sort":               "/api/v1/products?sort=",
		"empty tag value":          "/api/v1/products?brand=",
		"empty repeated tag value": "/api/v1/products?storage=1tb&storage=",
	}
	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			assertInvalidQuery(t, do(t, newTestHandler(seededStore()), http.MethodGet, target, nil))
		})
	}
}

func assertInvalidQuery(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	if body := decodeBody[errorEnvelope](t, rec); body.Error.Code != codeInvalidQuery {
		t.Fatalf("expected code %s, got %+v", codeInvalidQuery, body.Error)
	}
}
