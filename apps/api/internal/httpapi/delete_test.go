package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"pclaptop/api/internal/store"
)

func TestDeleteProduct(t *testing.T) {
	st := seededStore()
	h := newTestHandler(st)

	rec := do(t, h, http.MethodDelete, "/api/v1/products/asus-tuf-a15", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("a 204 must not carry a body, got %q", rec.Body.String())
	}
	if _, err := st.GetProduct(context.Background(), "asus-tuf-a15"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the product must be gone, got %v", err)
	}

	// Deleting it again is a 404, not a silent success: the client learns the
	// product was already gone instead of believing it removed something.
	rec = do(t, h, http.MethodDelete, "/api/v1/products/asus-tuf-a15", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	body := decodeBody[errorEnvelope](t, rec)
	if body.Error.Code != "not_found" {
		t.Fatalf("expected code not_found, got %+v", body.Error)
	}
	if !strings.Contains(body.Error.Message, "asus-tuf-a15") {
		t.Fatalf("the 404 should name the slug the client asked for, got %q", body.Error.Message)
	}
}

func TestDeleteCategoryRefusesWhileProductsPointAtIt(t *testing.T) {
	st := seededStore()
	h := newTestHandler(st)

	rec := do(t, h, http.MethodDelete, "/api/v1/categories/equipos", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
	body := decodeBody[errorEnvelope](t, rec)
	if body.Error.Code != "conflict" {
		t.Fatalf("expected code conflict, got %+v", body.Error)
	}
	if body.Error.Message != "the resource is still in use" {
		t.Fatalf("expected the fixed in-use message, got %q", body.Error.Message)
	}
	if _, err := st.GetCategory(context.Background(), "equipos"); err != nil {
		t.Fatalf("a refused delete must leave the category in place: %v", err)
	}
}

func TestDeleteCategoryOnceNoProductPointsAtIt(t *testing.T) {
	st := seededStore()
	h := newTestHandler(st)

	for _, slug := range []string{"asus-tuf-a15", "lg-ultragear-24"} {
		rec := do(t, h, http.MethodDelete, "/api/v1/products/"+slug, nil)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("deleting product %s: expected 204, got %d", slug, rec.Code)
		}
	}

	rec := do(t, h, http.MethodDelete, "/api/v1/categories/equipos", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := st.GetCategory(context.Background(), "equipos"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the category must be gone, got %v", err)
	}
}

func TestDeleteRejectsQueryParameters(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodDelete, "/api/v1/products/asus-tuf-a15?force=true", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	body := decodeBody[errorEnvelope](t, rec)
	if body.Error.Code != "invalid_query" {
		t.Fatalf("expected code invalid_query, got %+v", body.Error)
	}
}

func TestDeleteWriteFailureIsA500(t *testing.T) {
	st := seededStore()
	st.deleteErr = errors.New("disk on fire")
	rec := do(t, newTestHandler(st), http.MethodDelete, "/api/v1/products/asus-tuf-a15", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	body := decodeBody[errorEnvelope](t, rec)
	if body.Error.Code != "internal" {
		t.Fatalf("expected code internal, got %+v", body.Error)
	}
}
