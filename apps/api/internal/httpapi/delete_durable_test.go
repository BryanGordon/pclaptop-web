package httpapi

import (
	"net/http"
	"testing"
)

// DELETE on a collection is not a route: the verb list is the one the collection
// accepts, not the one its items accept.
func TestDeleteCategoriesCollectionIsMethodNotAllowed(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodDelete, "/api/v1/categories", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != "GET, POST" {
		t.Fatalf("expected an Allow: GET, POST header, got %q", got)
	}
}

// A 204 has no representation, so it must not announce one.
func TestDeleteProduct204CarriesNoBody(t *testing.T) {
	rec := do(t, newTestHandler(seededStore()), http.MethodDelete, "/api/v1/products/asus-tuf-a15", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("a 204 must not carry a body, got %q", rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "" {
		t.Fatalf("a 204 must not declare a content type, got %q", ct)
	}
}
