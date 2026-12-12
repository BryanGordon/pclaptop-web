// Package httpapi is the HTTP transport: it turns store.Store calls into the
// REST surface the storefront consumes, and nothing more. It knows the store
// port, never a file, a database or a CMS — that is what makes the data source
// swappable without touching this package.
package httpapi

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"pclaptop/api/internal/auth"
	"pclaptop/api/internal/store"
)

// Authenticator is the session boundary the transport depends on. The real
// implementation is internal/auth.Service; tests replace it with a fake.
type Authenticator interface {
	SignIn(email, password string) (auth.Session, error)
	Verify(token string) (auth.User, error)
}

// Config is what the transport needs from the outside world.
type Config struct {
	// Logger receives one line per request and every recovered panic. Nil falls
	// back to slog.Default().
	Logger *slog.Logger

	// AllowedOrigins lists the browser origins allowed to call the API. Use "*"
	// only while developing.
	AllowedOrigins []string

	// Auth is the session service. Nil leaves the catalogue working and makes
	// the auth endpoints answer 503.
	Auth Authenticator

	// AuthCookieName is the HttpOnly cookie that carries the Supabase access
	// token. Empty falls back to "pcl_session".
	AuthCookieName string

	// AuthCookieSecure marks the cookie Secure. Keep it false only on plain
	// HTTP during local development.
	AuthCookieSecure bool

	// RevalidateSecret enables POST /internal/cache/flush, the endpoint the
	// publish webhook calls. Empty leaves the route unregistered: a
	// cache-buster without a secret must not exist.
	RevalidateSecret string

	// Now is the clock the "new" filter reads. Nil means time.Now.
	Now func() time.Time
}

// Server holds the dependencies the handlers need.
type Server struct {
	store            store.Store
	log              *slog.Logger
	now              func() time.Time
	auth             Authenticator
	authCookieName   string
	authCookieSecure bool
	revalidateSecret string
}

// New builds the router and the middleware stack.
//
// Routes are registered by path and the method is checked inside each handler,
// so a wrong method gets the same JSON error envelope as every other failure
// instead of net/http's plain-text default.
func New(st store.Store, cfg Config) http.Handler {
	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	cookieName := strings.TrimSpace(cfg.AuthCookieName)
	if cookieName == "" {
		cookieName = "pcl_session"
	}
	s := &Server{
		store:            st,
		log:              log,
		now:              now,
		auth:             cfg.Auth,
		authCookieName:   cookieName,
		authCookieSecure: cfg.AuthCookieSecure,
		revalidateSecret: strings.TrimSpace(cfg.RevalidateSecret),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.health)
	mux.HandleFunc("/api/v1/products", s.products)
	mux.HandleFunc("/api/v1/categories", s.categories)
	mux.HandleFunc("/api/v1/auth/login", s.login)
	mux.HandleFunc("/api/v1/auth/me", s.me)
	mux.HandleFunc("/api/v1/auth/logout", s.logout)
	// Only registered when a secret exists: a cache-buster that anyone can call
	// is a denial-of-service lever, not an operational tool.
	if s.revalidateSecret != "" {
		mux.HandleFunc("/internal/cache/flush", s.flushCache)
	}
	mux.HandleFunc("/", s.notFound)

	// CORS is outermost: its headers must reach the browser even when a deeper
	// layer answers with an error or a panic is recovered.
	return withCORS(cfg.AllowedOrigins, observe(log, mux))
}
