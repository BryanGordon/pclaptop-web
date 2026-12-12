package httpapi

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// cacheFlusher is an optional capability of a store adapter: the Sanity adapter
// keeps the catalogue in memory, so a publish has to invalidate it. It is not
// part of store.Store because the JSON adapter reads files and has nothing to
// flush.
type cacheFlusher interface {
	FlushCache()
}

// flushCache drops the adapter's cached catalogue. The publish webhook calls it
// before purging the page cache: purging the pages first would make the next
// visitor regenerate them from a stale copy and cache that HTML for another day.
//
// The route only exists when a secret is configured (see server.go), so a
// cache-buster cannot be reached by guessing the path.
func (s *Server) flushCache(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		allowMethods(w, http.MethodPost)
		return
	}
	if !s.authorizedFlush(r) {
		writeError(w, http.StatusUnauthorized, codeUnauthenticated,
			"missing or invalid revalidation secret")
		return
	}

	flusher, ok := s.store.(cacheFlusher)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"flushed": false,
			"reason":  "this catalogue source keeps no cache",
		})
		return
	}

	flusher.FlushCache()
	writeJSON(w, http.StatusOK, map[string]any{"flushed": true})
}

// authorizedFlush compares the bearer token in constant time, so the secret
// cannot be guessed by measuring how far the comparison got.
func (s *Server) authorizedFlush(r *http.Request) bool {
	presented := r.Header.Get("Authorization")
	if !strings.HasPrefix(presented, "Bearer ") {
		return false
	}
	presented = strings.TrimPrefix(presented, "Bearer ")
	if presented == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(presented), []byte(s.revalidateSecret)) == 1
}
