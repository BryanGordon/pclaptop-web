package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/store"
)

const updateProductBody = `{"model": "Monitor 27 Pro", "price": {"amount": 250}}`

const updateCategoryBody = `{"label": "Pantallas"}`

func TestUpdateProduct(t *testing.T) {
	st := seededStore()
	h := newTestHandler(st)

	rec := doBody(t, h, http.MethodPatch, "/api/v1/products/asus-tuf-a15", "application/json", updateProductBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeBody[productItem](t, rec)
	if body.Data.Slug != "asus-tuf-a15" {
		t.Fatalf("the slug must not change, got %q", body.Data.Slug)
	}
	if body.Data.Model != "Monitor 27 Pro" {
		t.Fatalf("the model was not applied: %q", body.Data.Model)
	}
	if body.Data.Price.Amount != 250 {
		t.Fatalf("the amount was not applied: %v", body.Data.Price.Amount)
	}
	if body.Data.Price.Currency != "USD" {
		t.Fatalf("the currency must not change, got %q", body.Data.Price.Currency)
	}

	// The change is visible through the same store.
	rec = do(t, h, http.MethodGet, "/api/v1/products/asus-tuf-a15", nil)
	if got := decodeBody[productItem](t, rec).Data.Model; got != "Monitor 27 Pro" {
		t.Fatalf("the update was not persisted in the store, got %q", got)
	}
}

// TestUpdateProductIsPartial pins the difference from PUT: a body with one key
// changes one field and leaves every other stored value alone.
func TestUpdateProductIsPartial(t *testing.T) {
	st := seededStore()
	before := st.products[0]

	rec := doBody(t, newTestHandler(st), http.MethodPatch, "/api/v1/products/asus-tuf-a15", "application/json", `{"model": "Asus TUF A15 (2026)"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	after := st.products[0]

	if after.Model != "Asus TUF A15 (2026)" {
		t.Fatalf("model was not applied: %q", after.Model)
	}
	if after.Category != before.Category || after.Price != before.Price || !equalStrings(after.Specs, before.Specs) {
		t.Fatalf("a partial update changed an absent field: before %+v, after %+v", before, after)
	}
}

// TestUpdateProductRejectsServerOwnedFields pins the mutable set at the public
// interface: the client cannot rename the resource, change the price currency,
// backdate the creation or choose the image dimensions, and the generic message
// never names the rejected field.
func TestUpdateProductRejectsServerOwnedFields(t *testing.T) {
	cases := []struct {
		name  string
		field string
		body  string
	}{
		{"slug", "slug", `{"slug": "other-slug"}`},
		{"price currency", "currency", `{"price": {"amount": 1, "currency": "EUR"}}`},
		{"createdAt", "createdAt", `{"createdAt": "2026-01-01T00:00:00Z"}`},
		{"image width", "width", `{"image": {"url": "/media/m.webp", "alt": "M", "width": 800}}`},
		{"image height", "height", `{"image": {"url": "/media/m.webp", "alt": "M", "height": 600}}`},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			st := seededStore()
			rec := doBody(t, newTestHandler(st), http.MethodPatch, "/api/v1/products/asus-tuf-a15", "application/json", tt.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
			if got := decodeBody[errorEnvelope](t, rec).Error.Message; got != "the body does not match the product contract" {
				t.Fatalf("unexpected message %q", got)
			}
			if strings.Contains(rec.Body.String(), tt.field) {
				t.Fatalf("the message must not name the rejected field: %s", rec.Body.String())
			}
			if st.lastUpdate.Model != nil || st.lastUpdate.Price != nil {
				t.Fatal("a rejected body must not reach the store")
			}
		})
	}
}

func TestUpdateProductRejectsAnEmptyPatch(t *testing.T) {
	st := seededStore()
	rec := doBody(t, newTestHandler(st), http.MethodPatch, "/api/v1/products/asus-tuf-a15", "application/json", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := decodeBody[errorEnvelope](t, rec).Error.Code; got != codeInvalidBody {
		t.Fatalf("expected code %s, got %q", codeInvalidBody, got)
	}
	if st.lastUpdate.Model != nil {
		t.Fatal("an empty patch must not reach the store")
	}
}

func TestUpdateProductNotFound(t *testing.T) {
	rec := doBody(t, newTestHandler(seededStore()), http.MethodPatch, "/api/v1/products/nope", "application/json", updateProductBody)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeBody[errorEnvelope](t, rec)
	if body.Error.Code != codeNotFound {
		t.Fatalf("expected code %s, got %+v", codeNotFound, body.Error)
	}
	if !strings.Contains(body.Error.Message, "nope") {
		t.Fatalf("the 404 should name the slug the client asked for, got %q", body.Error.Message)
	}
}

func TestUpdateProductRejectsQueryParameters(t *testing.T) {
	rec := doBody(t, newTestHandler(seededStore()), http.MethodPatch, "/api/v1/products/asus-tuf-a15?force=true", "application/json", updateProductBody)
	assertInvalidQuery(t, rec)
}

func TestUpdateProductContentTypeAndSize(t *testing.T) {
	t.Run("missing content type", func(t *testing.T) {
		rec := doBody(t, newTestHandler(seededStore()), http.MethodPatch, "/api/v1/products/asus-tuf-a15", "", updateProductBody)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("expected 415, got %d", rec.Code)
		}
	})

	t.Run("oversized body", func(t *testing.T) {
		body := `{"model": "` + strings.Repeat("a", maxBodyBytes) + `"}`
		rec := doBody(t, newTestHandler(seededStore()), http.MethodPatch, "/api/v1/products/asus-tuf-a15", "application/json", body)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("expected 413, got %d", rec.Code)
		}
	})
}

// TestUpdateProductMapsStoreOutcomes pins the translation from the port's
// sentinels to the error contract.
func TestUpdateProductMapsStoreOutcomes(t *testing.T) {
	t.Run("catalogue rule", func(t *testing.T) {
		st := seededStore()
		st.updateErr = store.InvalidError{Reason: `category "impresoras" does not exist`}
		rec := doBody(t, newTestHandler(st), http.MethodPatch, "/api/v1/products/asus-tuf-a15", "application/json", updateProductBody)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
		body := decodeBody[errorEnvelope](t, rec)
		if body.Error.Code != codeInvalidBody {
			t.Fatalf("expected code %s, got %+v", codeInvalidBody, body.Error)
		}
		if !strings.Contains(body.Error.Message, "impresoras") {
			t.Fatalf("expected the message to name the offending value, got %q", body.Error.Message)
		}
	})

	t.Run("write failure stays internal", func(t *testing.T) {
		st := seededStore()
		st.updateErr = errors.New("the disk caught fire")
		rec := doBody(t, newTestHandler(st), http.MethodPatch, "/api/v1/products/asus-tuf-a15", "application/json", updateProductBody)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %d", rec.Code)
		}
		if strings.Contains(rec.Body.String(), "caught fire") {
			t.Fatal("the internal message leaked to the client")
		}
	})
}

// TestUpdateProductClearsOptionalObjects pins the null-clearing rule at the
// public interface: an explicit null removes the object, and onOffer: false
// clears the flag.
func TestUpdateProductClearsOptionalObjects(t *testing.T) {
	st := seededStore()
	st.products[0].Tags = &catalog.Tags{Brand: "asus"}
	st.products[0].OfferPrice = &catalog.Price{Amount: 1200, Currency: "USD"}
	st.products[0].OnOffer = true

	rec := doBody(t, newTestHandler(st), http.MethodPatch, "/api/v1/products/asus-tuf-a15", "application/json",
		`{"tags": null, "offerPrice": null, "onOffer": false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeBody[productItem](t, rec)
	if body.Data.Tags != nil {
		t.Fatalf("tags were not cleared: %+v", body.Data.Tags)
	}
	if body.Data.OfferPrice != nil {
		t.Fatalf("offerPrice was not cleared: %+v", body.Data.OfferPrice)
	}
	if body.Data.OnOffer {
		t.Fatal("onOffer: false did not clear the flag")
	}
}

func TestUpdateCategory(t *testing.T) {
	st := seededStore()
	h := newTestHandler(st)

	rec := doBody(t, h, http.MethodPatch, "/api/v1/categories/monitores", "application/json", updateCategoryBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeBody[categoryItem](t, rec)
	if body.Data.Slug != "monitores" {
		t.Fatalf("the slug must not change, got %q", body.Data.Slug)
	}
	if body.Data.Label != "Pantallas" {
		t.Fatalf("the label was not applied: %q", body.Data.Label)
	}

	// The change is visible through the same store.
	if got, err := st.GetCategory(context.Background(), "monitores"); err != nil || got.Label != "Pantallas" {
		t.Fatalf("the update was not persisted in the store: %+v, %v", got, err)
	}
}

func TestUpdateCategoryClearsDescriptionAndImage(t *testing.T) {
	st := seededStore()
	st.categories[0].Description = "Laptops y desktops."
	st.categories[0].Image = &catalog.Image{URL: "/media/equipos.webp", Alt: "Equipos"}

	rec := doBody(t, newTestHandler(st), http.MethodPatch, "/api/v1/categories/equipos", "application/json",
		`{"description": "", "image": null}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeBody[categoryItem](t, rec)
	if body.Data.Description != "" {
		t.Fatalf("the description was not cleared: %q", body.Data.Description)
	}
	if body.Data.Image != nil {
		t.Fatalf("the image was not cleared: %+v", body.Data.Image)
	}
}

func TestUpdateCategoryRejectsTheSlug(t *testing.T) {
	st := seededStore()
	rec := doBody(t, newTestHandler(st), http.MethodPatch, "/api/v1/categories/monitores", "application/json", `{"slug": "pantallas"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := decodeBody[errorEnvelope](t, rec).Error.Message; got != "the body does not match the category contract" {
		t.Fatalf("unexpected message %q", got)
	}
}

func TestUpdateCategoryRejectsAnEmptyPatch(t *testing.T) {
	rec := doBody(t, newTestHandler(seededStore()), http.MethodPatch, "/api/v1/categories/monitores", "application/json", `{}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := decodeBody[errorEnvelope](t, rec).Error.Code; got != codeInvalidBody {
		t.Fatalf("expected code %s, got %q", codeInvalidBody, got)
	}
}

func TestUpdateCategoryNotFound(t *testing.T) {
	rec := doBody(t, newTestHandler(seededStore()), http.MethodPatch, "/api/v1/categories/nope", "application/json", updateCategoryBody)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(decodeBody[errorEnvelope](t, rec).Error.Message, "nope") {
		t.Fatal("the 404 should name the slug the client asked for")
	}
}

func TestUpdateCategoryWriteFailureIsA500(t *testing.T) {
	st := seededStore()
	st.updateErr = errors.New("disk on fire")
	rec := doBody(t, newTestHandler(st), http.MethodPatch, "/api/v1/categories/monitores", "application/json", updateCategoryBody)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if got := decodeBody[errorEnvelope](t, rec).Error.Code; got != codeInternal {
		t.Fatalf("expected code %s, got %q", codeInternal, got)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
