package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"pclaptop/api/internal/catalog"
	"pclaptop/api/internal/store"
)

// health answers the liveness probe. It is deliberately outside the /api/v1
// envelope: it reports the process, not a catalogue resource.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if !allowGet(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// products serves the collection: GET lists, POST creates. Any other verb gets
// the contract envelope naming the ones the route accepts.
func (s *Server) products(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listProducts(w, r)
	case http.MethodPost:
		s.createProduct(w, r)
	default:
		allowMethods(w, http.MethodGet, http.MethodPost)
	}
}

// listProducts serves the catalogue, optionally narrowed with the query
// filters: category, the tag facets, price range, offers and new arrivals.
func (s *Server) listProducts(w http.ResponseWriter, r *http.Request) {
	filter, err := parseProductQuery(r.URL.Query(), s.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidQuery, err.Error())
		return
	}
	vocabulary, err := s.store.Vocabulary(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if err := rejectUndeclaredValues(filter, vocabulary); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidQuery, err.Error())
		return
	}
	products, err := s.store.ListProducts(r.Context(), filter)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if products == nil {
		// A nil slice marshals to null; the contract promises an array.
		products = []catalog.Product{}
	}
	writeJSON(w, http.StatusOK, listResponse[catalog.Product]{
		Data: products,
		Meta: meta{Count: len(products)},
	})
}

// productItem serves one product: GET reads it, PATCH updates it and DELETE
// removes it. Any other verb gets the contract envelope naming the ones the
// route accepts.
func (s *Server) productItem(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.getProduct(w, r)
	case http.MethodPatch:
		s.updateProduct(w, r)
	case http.MethodDelete:
		s.deleteProduct(w, r)
	default:
		allowMethods(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
	}
}

// getProduct serves one product by slug.
func (s *Server) getProduct(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	product, err := s.store.GetProduct(r.Context(), slug)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, fmt.Sprintf("product %q not found", slug))
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, itemResponse[catalog.Product]{Data: product})
}

// categories serves the collection: GET lists, POST creates.
func (s *Server) categories(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listCategories(w, r)
	case http.MethodPost:
		s.createCategory(w, r)
	default:
		allowMethods(w, http.MethodGet, http.MethodPost)
	}
}

// listCategories serves every category, ready for the storefront menus.
func (s *Server) listCategories(w http.ResponseWriter, r *http.Request) {
	if !checkQuery(w, r) {
		return
	}
	categories, err := s.store.ListCategories(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if categories == nil {
		categories = []catalog.Category{}
	}
	writeJSON(w, http.StatusOK, listResponse[catalog.Category]{
		Data: categories,
		Meta: meta{Count: len(categories)},
	})
}

// categoryItem serves one category: GET reads it, PATCH updates it and DELETE
// removes it.
func (s *Server) categoryItem(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.getCategory(w, r)
	case http.MethodPatch:
		s.updateCategory(w, r)
	case http.MethodDelete:
		s.deleteCategory(w, r)
	default:
		allowMethods(w, http.MethodGet, http.MethodPatch, http.MethodDelete)
	}
}

// getCategory serves one category by slug.
func (s *Server) getCategory(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	category, err := s.store.GetCategory(r.Context(), slug)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, fmt.Sprintf("category %q not found", slug))
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, itemResponse[catalog.Category]{Data: category})
}

// notFound answers every path the router does not know.
func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, codeNotFound,
		fmt.Sprintf("no route for %s %s", r.Method, r.URL.Path))
}

// internalError logs the real cause and returns a generic message: the client
// keeps a stable contract, the operator keeps the detail, and the detail never
// leaks out of the server.
func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("request failed",
		"method", r.Method,
		"path", r.URL.Path,
		"error", err,
	)
	writeError(w, http.StatusInternalServerError, codeInternal, "the server could not complete the request")
}

// allowGet guards the endpoints that only read: the probe and the single-item
// routes. It answers 405 with the contract envelope when the method is not GET.
func allowGet(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet {
		return true
	}
	allowMethods(w, http.MethodGet)
	return false
}

// allowMethods answers 405 naming the verbs the route accepts, so a client that
// guessed wrong is told what to send instead of being left to the docs.
func allowMethods(w http.ResponseWriter, methods ...string) {
	w.Header().Set("Allow", strings.Join(methods, ", "))
	writeError(w, http.StatusMethodNotAllowed, codeMethodNotAllowed,
		fmt.Sprintf("this endpoint only accepts %s", strings.Join(methods, " and ")))
}

// checkQuery enforces the endpoint's query contract: only the parameters it
// declares, each one once, each one with a value. A typo would otherwise filter
// nothing and return the whole collection with a 200, which is the wrong answer
// delivered silently.
//
// A trailing "?" with nothing after it is not an error: RFC 3986 calls it the
// same URL as no query, and clients disagree on preserving it, so rejecting it
// would depend on the caller instead of on the request.
func checkQuery(w http.ResponseWriter, r *http.Request, allowed ...string) bool {
	query := r.URL.Query()
	known := make(map[string]struct{}, len(allowed))
	for _, name := range allowed {
		known[name] = struct{}{}
	}

	for name, values := range query {
		if _, ok := known[name]; !ok {
			writeError(w, http.StatusBadRequest, codeInvalidQuery, fmt.Sprintf("unknown query parameter %q", name))
			return false
		}
		if len(values) > 1 {
			writeError(w, http.StatusBadRequest, codeInvalidQuery, fmt.Sprintf("query parameter %q must not be repeated", name))
			return false
		}
		if values[0] == "" {
			writeError(w, http.StatusBadRequest, codeInvalidQuery, fmt.Sprintf("query parameter %q must not be empty", name))
			return false
		}
	}
	return true
}
