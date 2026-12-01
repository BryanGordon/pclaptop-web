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

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/store"
)

const testOrigin = "http://localhost:4321"

// fakeStore gives the transport tests full control: canned data, injected
// errors and a panicking path for the recovery middleware.
type fakeStore struct {
	products   []catalog.Product
	categories []catalog.Category

	listErr    error
	getErr     error
	panicNow   bool
	lastFilter store.ProductFilter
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
	rec := do(t, newTestHandler(seededStore()), http.MethodPost, "/api/v1/products", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
	body := decodeBody[errorEnvelope](t, rec)
	if body.Error.Code != "method_not_allowed" {
		t.Fatalf("expected code method_not_allowed, got %+v", body.Error)
	}
	if got := rec.Header().Get("Allow"); got != "GET" {
		t.Fatalf("expected an Allow: GET header, got %q", got)
	}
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
}

func TestCORSPreflight(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodOptions, "/api/v1/products", map[string]string{
		"Origin":                        testOrigin,
		"Access-Control-Request-Method": "GET",
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, "GET") {
		t.Fatalf("expected GET in allow-methods, got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Fatalf("expected the configured origin, got %q", got)
	}
}

func TestCORSHeadersArePresentOnErrors(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodPost, "/api/v1/products", map[string]string{"Origin": testOrigin})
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

func assertInvalidQuery(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	if body := decodeBody[errorEnvelope](t, rec); body.Error.Code != codeInvalidQuery {
		t.Fatalf("expected code %s, got %+v", codeInvalidQuery, body.Error)
	}
}
