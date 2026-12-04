package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/catalogschema"
	"pclaptop/api/internal/store"
)

// maxBodyBytes caps a create body. A product is a few hundred bytes; a megabyte
// leaves room for a generous specs list and still keeps a stray upload from
// exhausting memory.
const maxBodyBytes = 1 << 20

// createProduct stores one product and answers 201 with the stored resource and
// a Location header pointing at its new URL. The creation date is not the
// client's to send: it is stamped from the server clock, which is what makes the
// "new" filter honest.
func (s *Server) createProduct(w http.ResponseWriter, r *http.Request) {
	if !checkQuery(w, r) {
		return
	}
	body, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	if err := catalogschema.ValidateNewProduct(body); err != nil {
		s.rejectBody(w, r, "product", err)
		return
	}
	input, err := decodeJSON[catalog.NewProduct](body)
	if err != nil {
		s.rejectBody(w, r, "product", err)
		return
	}

	product, err := s.store.CreateProduct(r.Context(), input.Product(s.now().UTC()))
	if err != nil {
		s.writeCreateError(w, r, err)
		return
	}

	w.Header().Set("Location", "/api/v1/products/"+product.Slug)
	writeJSON(w, http.StatusCreated, itemResponse[catalog.Product]{Data: product})
}

// createCategory stores one category. Its body is the resource itself: every
// field it has is something the client owns.
func (s *Server) createCategory(w http.ResponseWriter, r *http.Request) {
	if !checkQuery(w, r) {
		return
	}
	body, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	if err := catalogschema.ValidateCategory(body); err != nil {
		s.rejectBody(w, r, "category", err)
		return
	}
	category, err := decodeJSON[catalog.Category](body)
	if err != nil {
		s.rejectBody(w, r, "category", err)
		return
	}

	category, err = s.store.CreateCategory(r.Context(), category)
	if err != nil {
		s.writeCreateError(w, r, err)
		return
	}

	w.Header().Set("Location", "/api/v1/categories/"+category.Slug)
	writeJSON(w, http.StatusCreated, itemResponse[catalog.Category]{Data: category})
}

// rejectBody answers a 400 with a fixed sentence and keeps the detail in the
// log. The schema knows which fields are missing, which patterns failed and
// which properties are not allowed; echoing that back would hand a client a map
// of the validation rules, so the response says only that the body is wrong.
func (s *Server) rejectBody(w http.ResponseWriter, r *http.Request, resource string, err error) {
	s.log.Warn("rejected request body",
		"method", r.Method,
		"path", r.URL.Path,
		"error", err,
	)
	writeError(w, http.StatusBadRequest, codeInvalidBody,
		"the body does not match the "+resource+" contract")
}

// writeCreateError maps the store's create outcomes onto the error contract: a
// taken slug is a conflict, a body that breaks a catalogue rule is the client's,
// and anything else is ours to log behind a generic 500. The store's
// InvalidError reasons are written for a client: they name the field and the
// value, never the rules or the vocabulary behind them. A ConflictError reason
// names the slug that is taken, which is operator detail: it goes to the log and
// the client only learns that the slug is unavailable.
func (s *Server) writeCreateError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrConflict):
		s.log.Warn("rejected duplicate slug",
			"method", r.Method,
			"path", r.URL.Path,
			"error", err,
		)
		writeError(w, http.StatusConflict, codeConflict, "the resource already exists")
	case errors.Is(err, store.ErrInvalid):
		writeError(w, http.StatusBadRequest, codeInvalidBody, err.Error())
	default:
		s.internalError(w, r, err)
	}
}

// readJSONBody reads the request body as JSON, enforcing the media type and the
// size cap. It returns the raw bytes so the generated schema validates exactly
// what the client sent, before any decoding can hide a mistake.
func readJSONBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if !hasJSONMediaType(r.Header.Get("Content-Type")) {
		writeError(w, http.StatusUnsupportedMediaType, codeUnsupportedMediaType,
			"the body must be sent as application/json")
		return nil, false
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, codePayloadTooLarge,
			fmt.Sprintf("the body must not exceed %d bytes", maxBodyBytes))
		return nil, false
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidBody, "the body could not be read")
		return nil, false
	}
	if len(bytes.TrimSpace(body)) == 0 {
		writeError(w, http.StatusBadRequest, codeInvalidBody, "the body must not be empty")
		return nil, false
	}
	return body, true
}

// hasJSONMediaType accepts application/json with or without parameters, which is
// what fetch and curl send for a JSON body. Any other type is a client bug worth
// naming instead of guessing around.
func hasJSONMediaType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return mediaType == "application/json"
}

// decodeJSON turns the body into T strictly: an unknown field is an error and
// trailing content means the client sent two documents. The schema already
// rejected most of this; repeating it keeps the handler correct by itself.
func decodeJSON[T any](body []byte) (T, error) {
	var value T
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&value); err != nil {
		return value, fmt.Errorf("the body is not a valid document: %w", err)
	}
	var trailing json.RawMessage
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return value, errors.New("the body must hold exactly one JSON document")
	}
	return value, nil
}
