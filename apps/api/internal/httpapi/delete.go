package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"pclaptop/api/internal/store"
)

// deleteProduct removes one product and answers 204: the resource is gone, so
// there is nothing to return. Deleting it again is a 404, not a silent success,
// so a client that lost track learns the product was already gone.
func (s *Server) deleteProduct(w http.ResponseWriter, r *http.Request) {
	if !checkQuery(w, r) {
		return
	}
	slug := r.PathValue("slug")
	if err := s.store.DeleteProduct(r.Context(), slug); err != nil {
		s.writeDeleteError(w, r, "product", slug, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteCategory removes one category and answers 204. A category a product
// still points at is a conflict: the catalogue must never keep a reference to a
// category that no longer exists.
func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	if !checkQuery(w, r) {
		return
	}
	slug := r.PathValue("slug")
	if err := s.store.DeleteCategory(r.Context(), slug); err != nil {
		s.writeDeleteError(w, r, "category", slug, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeDeleteError maps the store's delete outcomes onto the error contract. A
// missing slug is a 404 that names it, because the client already knows which one
// it asked for. A conflict means something still depends on the resource; the
// reason (which category, how many products) is operator detail, so the client
// only learns that the resource is in use. Anything else is ours to log behind a
// generic 500.
func (s *Server) writeDeleteError(w http.ResponseWriter, r *http.Request, resource, slug string, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, fmt.Sprintf("%s %q not found", resource, slug))
	case errors.Is(err, store.ErrConflict):
		s.log.Warn("rejected delete of a resource still in use",
			"method", r.Method,
			"path", r.URL.Path,
			"error", err,
		)
		writeError(w, http.StatusConflict, codeConflict, "the resource is still in use")
	default:
		s.internalError(w, r, err)
	}
}
