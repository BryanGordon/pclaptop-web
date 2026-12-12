package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"testing"

	"pclaptop/api/internal/store"
)

// flusherStore is a fakeStore that can flush, so the positive path is covered
// without a real Sanity adapter.
type flusherStore struct {
	*fakeStore
	flushes int
}

func (s *flusherStore) FlushCache() { s.flushes++ }

func newFlushHandler(st store.Store, secret string) http.Handler {
	return New(st, Config{
		Logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
		AllowedOrigins:   []string{testOrigin},
		RevalidateSecret: secret,
	})
}

type flushResponse struct {
	Flushed bool   `json:"flushed"`
	Reason  string `json:"reason"`
}

func TestFlushRequiresTheConfiguredSecret(t *testing.T) {
	t.Run("route does not exist without a secret", func(t *testing.T) {
		h := newFlushHandler(&fakeStore{}, "")

		rec := do(t, h, http.MethodPost, "/internal/cache/flush", nil)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("missing token is rejected", func(t *testing.T) {
		h := newFlushHandler(&fakeStore{}, "s3cret")

		rec := do(t, h, http.MethodPost, "/internal/cache/flush", nil)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})

	t.Run("wrong token is rejected", func(t *testing.T) {
		h := newFlushHandler(&fakeStore{}, "s3cret")

		rec := do(t, h, http.MethodPost, "/internal/cache/flush", map[string]string{
			"Authorization": "Bearer nope",
		})

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})

	t.Run("a token without the Bearer prefix is rejected", func(t *testing.T) {
		h := newFlushHandler(&fakeStore{}, "s3cret")

		rec := do(t, h, http.MethodPost, "/internal/cache/flush", map[string]string{
			"Authorization": "s3cret",
		})

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})
}

func TestFlushDropsTheAdapterCache(t *testing.T) {
	st := &flusherStore{fakeStore: &fakeStore{}}
	h := newFlushHandler(st, "s3cret")

	rec := do(t, h, http.MethodPost, "/internal/cache/flush", map[string]string{
		"Authorization": "Bearer s3cret",
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if body := decodeBody[flushResponse](t, rec); !body.Flushed {
		t.Fatalf("flushed = false, want true (%s)", body.Reason)
	}
	if st.flushes != 1 {
		t.Fatalf("FlushCache calls = %d, want 1", st.flushes)
	}
}

func TestFlushSkipsStoresWithoutACache(t *testing.T) {
	h := newFlushHandler(&fakeStore{}, "s3cret")

	rec := do(t, h, http.MethodPost, "/internal/cache/flush", map[string]string{
		"Authorization": "Bearer s3cret",
	})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := decodeBody[flushResponse](t, rec)
	if body.Flushed {
		t.Fatal("flushed = true, want false for a store with no cache")
	}
	if body.Reason == "" {
		t.Fatal("reason is empty: the caller cannot tell why nothing was flushed")
	}
}

func TestFlushRejectsOtherMethods(t *testing.T) {
	h := newFlushHandler(&fakeStore{}, "s3cret")

	rec := do(t, h, http.MethodGet, "/internal/cache/flush", map[string]string{
		"Authorization": "Bearer s3cret",
	})

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
	if allow := rec.Header().Get("Allow"); allow != http.MethodPost {
		t.Fatalf("Allow = %q, want %q", allow, http.MethodPost)
	}
}

// Guard: flusherStore must satisfy both the port and the optional capability,
// otherwise the positive test would exercise the wrong branch.
var _ interface {
	store.Store
	FlushCache()
} = (*flusherStore)(nil)
