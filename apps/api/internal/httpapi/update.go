package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/catalogschema"
	"pclaptop/api/internal/store"
)

// updateProduct applies a partial update to one product and answers 200 with the
// stored resource. Only the keys the body carries change; the slug identifies
// the resource in the path and the price currency, the creation date and the
// image dimensions stay server-owned, so a body that carries them is rejected
// instead of silently ignored.
func (s *Server) updateProduct(w http.ResponseWriter, r *http.Request) {
	if !checkQuery(w, r) {
		return
	}
	slug := r.PathValue("slug")
	body, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	if err := catalogschema.ValidateUpdateProduct(body); err != nil {
		s.rejectBody(w, r, "product", err)
		return
	}
	update, err := decodeJSON[catalog.UpdateProduct](body)
	if err != nil {
		s.rejectBody(w, r, "product", err)
		return
	}
	markNullProductFields(body, &update)

	product, err := s.store.UpdateProduct(r.Context(), slug, update)
	if err != nil {
		s.writeUpdateError(w, r, "product", slug, err)
		return
	}
	writeJSON(w, http.StatusOK, itemResponse[catalog.Product]{Data: product})
}

// updateCategory applies a partial update to one category and answers 200 with
// the stored resource. The slug lives in the path, so it is not part of the
// body; an explicit null clears the optional image and an empty description
// clears the text.
func (s *Server) updateCategory(w http.ResponseWriter, r *http.Request) {
	if !checkQuery(w, r) {
		return
	}
	slug := r.PathValue("slug")
	body, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	if err := catalogschema.ValidateUpdateCategory(body); err != nil {
		s.rejectBody(w, r, "category", err)
		return
	}
	update, err := decodeJSON[catalog.UpdateCategory](body)
	if err != nil {
		s.rejectBody(w, r, "category", err)
		return
	}
	markNullCategoryFields(body, &update)

	category, err := s.store.UpdateCategory(r.Context(), slug, update)
	if err != nil {
		s.writeUpdateError(w, r, "category", slug, err)
		return
	}
	writeJSON(w, http.StatusOK, itemResponse[catalog.Category]{Data: category})
}

// markNullProductFields reports an explicit JSON null for the two optional
// objects a plain pointer cannot tell from an absent key. The schema has already
// accepted the document, so the map decode cannot fail; a missing key leaves the
// flag alone and the field keeps its stored value.
func markNullProductFields(body []byte, update *catalog.UpdateProduct) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return
	}
	update.ClearTags = isNull(fields["tags"])
	update.ClearOfferPrice = isNull(fields["offerPrice"])
}

// markNullCategoryFields does the same for the category image.
func markNullCategoryFields(body []byte, update *catalog.UpdateCategory) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return
	}
	update.ClearImage = isNull(fields["image"])
}

// isNull reports whether a raw JSON value is the null literal. An absent key
// leaves the raw value empty, which is not null: it means "keep the stored
// value".
func isNull(raw json.RawMessage) bool {
	return len(raw) > 0 && bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// writeUpdateError maps the store's update outcomes onto the error contract: a
// missing slug is a 404 that names it, a result that breaks a catalogue rule is
// the client's 400, and anything else is ours to log behind a generic 500.
func (s *Server) writeUpdateError(w http.ResponseWriter, r *http.Request, resource, slug string, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, fmt.Sprintf("%s %q not found", resource, slug))
	case errors.Is(err, store.ErrInvalid):
		writeError(w, http.StatusBadRequest, codeInvalidBody, err.Error())
	default:
		s.internalError(w, r, err)
	}
}
