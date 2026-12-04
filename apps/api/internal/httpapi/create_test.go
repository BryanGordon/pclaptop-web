package httpapi

import (
	"bytes"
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

const newProductBody = `{
  "slug": "monitor-27",
  "model": "Monitor 27",
  "category": "monitores",
  "price": {"amount": 220, "currency": "USD"},
  "specs": ["27 pulgadas", "144Hz"],
  "image": {"url": "/media/monitores/m.webp", "alt": "Monitor 27"},
  "tags": {"brand": "lg"}
}`

const newCategoryBody = `{"slug": "sillas", "label": "Sillas"}`

// clockedHandler builds the API around a fixed clock so a test can assert the
// exact date the server stamps on a created product.
func clockedHandler(st store.Store, now time.Time) http.Handler {
	return New(st, Config{
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		AllowedOrigins: []string{testOrigin},
		Now:            func() time.Time { return now },
	})
}

func doBody(t *testing.T, h http.Handler, method, target, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCreateProduct(t *testing.T) {
	st := seededStore()
	now := time.Date(2026, 12, 3, 14, 30, 0, 0, time.UTC)
	h := clockedHandler(st, now)

	rec := doBody(t, h, http.MethodPost, "/api/v1/products", "application/json", newProductBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Location"); got != "/api/v1/products/monitor-27" {
		t.Fatalf("unexpected Location header %q", got)
	}
	body := decodeBody[productItem](t, rec)
	if body.Data.Slug != "monitor-27" || body.Data.Model != "Monitor 27" {
		t.Fatalf("unexpected payload: %+v", body.Data)
	}
	if !body.Data.CreatedAt.Equal(now) {
		t.Fatalf("expected the server clock %s, got %s", now, body.Data.CreatedAt)
	}
	if !st.lastProduct.CreatedAt.Equal(now) {
		t.Fatalf("the store received %s instead of the server clock", st.lastProduct.CreatedAt)
	}

	// The created product is part of the collection from that moment on.
	rec = do(t, h, http.MethodGet, "/api/v1/products/monitor-27", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("the created product is not readable: %d", rec.Code)
	}
}

func TestCreateProductRejectsAClientStampedDate(t *testing.T) {
	st := seededStore()
	body := strings.Replace(newProductBody, `"category": "monitores",`, `"category": "monitores", "createdAt": "2026-12-01T00:00:00Z",`, 1)

	rec := doBody(t, newTestHandler(st), http.MethodPost, "/api/v1/products", "application/json", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	envelope := decodeBody[errorEnvelope](t, rec)
	if envelope.Error.Code != codeInvalidBody {
		t.Fatalf("expected code %s, got %+v", codeInvalidBody, envelope.Error)
	}
	if envelope.Error.Message != "the body does not match the product contract" {
		t.Fatalf("unexpected message %q", envelope.Error.Message)
	}
	if strings.Contains(rec.Body.String(), "createdAt") {
		t.Fatalf("the message must not name the field it rejected: %s", rec.Body.String())
	}
	if st.lastProduct.Slug != "" {
		t.Fatal("a rejected body must not reach the store")
	}
}

func TestCreateProductContentType(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		want        int
	}{
		{name: "no content type", contentType: "", want: http.StatusUnsupportedMediaType},
		{name: "plain text", contentType: "text/plain", want: http.StatusUnsupportedMediaType},
		{name: "json with charset", contentType: "application/json; charset=utf-8", want: http.StatusCreated},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			rec := doBody(t, newTestHandler(seededStore()), http.MethodPost, "/api/v1/products", tt.contentType, newProductBody)
			if rec.Code != tt.want {
				t.Fatalf("expected %d, got %d: %s", tt.want, rec.Code, rec.Body.String())
			}
			if tt.want == http.StatusUnsupportedMediaType {
				if envelope := decodeBody[errorEnvelope](t, rec); envelope.Error.Code != codeUnsupportedMediaType {
					t.Fatalf("expected code %s, got %+v", codeUnsupportedMediaType, envelope.Error)
				}
			}
		})
	}
}

func TestCreateProductRejectsMalformedBodies(t *testing.T) {
	cases := map[string]string{
		"empty body":         "",
		"broken json":        `{"slug":`,
		"two documents":      `{} {}`,
		"missing slug":       `{"model": "M", "category": "monitores", "price": {"amount": 1, "currency": "USD"}, "specs": ["x"], "image": {"url": "u", "alt": "a"}}`,
		"empty storage list": strings.Replace(newProductBody, `"tags": {"brand": "lg"}`, `"tags": {"storage": []}`, 1),
		"negative price":     strings.Replace(newProductBody, `"amount": 220`, `"amount": -1`, 1),
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			st := seededStore()
			rec := doBody(t, newTestHandler(st), http.MethodPost, "/api/v1/products", "application/json", body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			if envelope := decodeBody[errorEnvelope](t, rec); envelope.Error.Code != codeInvalidBody {
				t.Fatalf("expected code %s, got %+v", codeInvalidBody, envelope.Error)
			}
			if st.lastProduct.Slug != "" {
				t.Fatal("a rejected body must not reach the store")
			}
		})
	}
}

// TestRejectedBodyKeepsTheRulesOutOfTheMessage pins both halves of one decision:
// the client gets a fixed sentence and the operator gets the detail in the log.
// The schema error names the missing fields, the patterns and the properties it
// does not allow, which is a map of the validation and must never cross the wire.
func TestRejectedBodyKeepsTheRulesOutOfTheMessage(t *testing.T) {
	var logs bytes.Buffer
	st := seededStore()
	h := New(st, Config{
		Logger:         slog.New(slog.NewTextHandler(&logs, nil)),
		AllowedOrigins: []string{testOrigin},
	})

	// Missing model, specs and image.
	body := `{"slug": "monitor-27", "category": "monitores", "price": {"amount": 1, "currency": "USD"}}`
	rec := doBody(t, h, http.MethodPost, "/api/v1/products", "application/json", body)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	envelope := decodeBody[errorEnvelope](t, rec)
	if envelope.Error.Message != "the body does not match the product contract" {
		t.Fatalf("unexpected message %q", envelope.Error.Message)
	}
	for _, leak := range []string{"specs", "model", "image", "required", "pattern", "additional"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Fatalf("the message leaked %q: %s", leak, rec.Body.String())
		}
	}
	if !strings.Contains(logs.String(), "specs") {
		t.Fatalf("the schema detail must reach the log, got %q", logs.String())
	}
	if st.lastProduct.Slug != "" {
		t.Fatal("a rejected body must not reach the store")
	}
}

func TestCreateProductRejectsAnOversizedBody(t *testing.T) {
	body := `{"slug": "` + strings.Repeat("a", maxBodyBytes) + `"}`
	rec := doBody(t, newTestHandler(seededStore()), http.MethodPost, "/api/v1/products", "application/json", body)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", rec.Code)
	}
	if envelope := decodeBody[errorEnvelope](t, rec); envelope.Error.Code != codePayloadTooLarge {
		t.Fatalf("expected code %s, got %+v", codePayloadTooLarge, envelope.Error)
	}
}

// TestCreateProductMapsStoreOutcomes pins the translation from the port's
// sentinels to the error contract.
func TestCreateProductMapsStoreOutcomes(t *testing.T) {
	cases := []struct {
		name        string
		storeErr    error
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{
			name:        "duplicate slug",
			storeErr:    store.ConflictError{Reason: `slug "monitor-27" already exists`},
			wantStatus:  http.StatusConflict,
			wantCode:    codeConflict,
			wantMessage: "the resource already exists",
		},
		{
			name:        "unknown category",
			storeErr:    store.InvalidError{Reason: `category "impresoras" does not exist`},
			wantStatus:  http.StatusBadRequest,
			wantCode:    codeInvalidBody,
			wantMessage: "impresoras",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			st := seededStore()
			st.createErr = tt.storeErr
			rec := doBody(t, newTestHandler(st), http.MethodPost, "/api/v1/products", "application/json", newProductBody)

			if rec.Code != tt.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tt.wantStatus, rec.Code, rec.Body.String())
			}
			envelope := decodeBody[errorEnvelope](t, rec)
			if envelope.Error.Code != tt.wantCode {
				t.Fatalf("expected code %s, got %+v", tt.wantCode, envelope.Error)
			}
			if !strings.Contains(envelope.Error.Message, tt.wantMessage) {
				t.Fatalf("expected the message to mention %q, got %q", tt.wantMessage, envelope.Error.Message)
			}
		})
	}

	t.Run("unexpected failure stays internal", func(t *testing.T) {
		st := seededStore()
		st.createErr = errors.New("the disk caught fire")
		rec := doBody(t, newTestHandler(st), http.MethodPost, "/api/v1/products", "application/json", newProductBody)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %d", rec.Code)
		}
		if strings.Contains(rec.Body.String(), "caught fire") {
			t.Fatal("the internal message leaked to the client")
		}
	})
}

// TestConflictKeepsTheSlugOutOfTheMessage mirrors the body rule: the slug that
// is already taken is operator detail, so it goes to the log and the client only
// learns that the slug is unavailable.
func TestConflictKeepsTheSlugOutOfTheMessage(t *testing.T) {
	var logs bytes.Buffer
	st := seededStore()
	st.createErr = store.ConflictError{Reason: `slug "monitor-27" already exists`}
	h := New(st, Config{
		Logger:         slog.New(slog.NewTextHandler(&logs, nil)),
		AllowedOrigins: []string{testOrigin},
	})

	rec := doBody(t, h, http.MethodPost, "/api/v1/products", "application/json", newProductBody)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
	envelope := decodeBody[errorEnvelope](t, rec)
	if envelope.Error.Message != "the resource already exists" {
		t.Fatalf("unexpected message %q", envelope.Error.Message)
	}
	if strings.Contains(rec.Body.String(), "slug") || strings.Contains(rec.Body.String(), "monitor-27") {
		t.Fatalf("the message must not name the field or the taken value: %s", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "monitor-27") {
		t.Fatalf("the slug must reach the log, got %q", logs.String())
	}
}

// TestCreateProductRejectsClientImageDimensions pins S10 at the public
// interface: the body carries only image.url and image.alt, and a rejected
// property never shows up in the message.
func TestCreateProductRejectsClientImageDimensions(t *testing.T) {
	for _, field := range []string{"width", "height"} {
		t.Run(field, func(t *testing.T) {
			body := strings.Replace(newProductBody,
				`"image": {"url": "/media/monitores/m.webp", "alt": "Monitor 27"}`,
				`"image": {"url": "/media/monitores/m.webp", "alt": "Monitor 27", "`+field+`": 1024}`,
				1)
			st := seededStore()
			rec := doBody(t, newTestHandler(st), http.MethodPost, "/api/v1/products", "application/json", body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			if got := decodeBody[errorEnvelope](t, rec).Error.Message; got != "the body does not match the product contract" {
				t.Fatalf("unexpected message %q", got)
			}
			if strings.Contains(rec.Body.String(), field) {
				t.Fatalf("the message must not name the rejected property: %s", rec.Body.String())
			}
			if st.lastProduct.Slug != "" {
				t.Fatal("a rejected body must not reach the store")
			}
		})
	}
}

func TestCreateProductRejectsAQueryString(t *testing.T) {
	rec := doBody(t, newTestHandler(seededStore()), http.MethodPost, "/api/v1/products?x=y", "application/json", newProductBody)
	assertInvalidQuery(t, rec)
}

func TestCreateCategory(t *testing.T) {
	st := seededStore()
	rec := doBody(t, newTestHandler(st), http.MethodPost, "/api/v1/categories", "application/json", newCategoryBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Location"); got != "/api/v1/categories/sillas" {
		t.Fatalf("unexpected Location header %q", got)
	}

	var body struct {
		Data catalog.Category `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if body.Data.Slug != "sillas" || body.Data.Label != "Sillas" {
		t.Fatalf("unexpected payload: %+v", body.Data)
	}

	// The body is the resource itself: the image the home tiles render is part
	// of it, so a complete image is accepted and reaches the store.
	withImage := `{"slug": "sillas", "label": "Sillas", "image": {"url": "/media/sillas.webp", "alt": "Sillas"}}`
	st = seededStore()
	rec = doBody(t, newTestHandler(st), http.MethodPost, "/api/v1/categories", "application/json", withImage)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if st.lastCategory.Image == nil || st.lastCategory.Image.URL != "/media/sillas.webp" {
		t.Fatalf("the image did not reach the store: %+v", st.lastCategory)
	}

	// An incomplete image is a client error like any other field.
	bad := `{"slug": "sillas", "label": "Sillas", "image": {"url": "/media/sillas.webp"}}`
	rec = doBody(t, newTestHandler(seededStore()), http.MethodPost, "/api/v1/categories", "application/json", bad)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// sortOrder is gone from the resource, so the body cannot carry it either.
	withSortOrder := `{"slug": "sillas", "label": "Sillas", "sortOrder": 3}`
	rec = doBody(t, newTestHandler(seededStore()), http.MethodPost, "/api/v1/categories", "application/json", withSortOrder)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	// A repeated slug is a conflict, exactly like products.
	st = seededStore()
	st.createErr = store.ConflictError{Reason: `slug "sillas" already exists`}
	rec = doBody(t, newTestHandler(st), http.MethodPost, "/api/v1/categories", "application/json", newCategoryBody)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rec.Code)
	}
}
