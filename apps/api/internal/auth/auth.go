// Package auth owns the Supabase session boundary: it signs a user in with
// email and password and verifies the access token the browser carries in its
// HttpOnly cookie. Nothing here knows about HTTP, cookies or the storefront.
package auth

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/supabase-community/supabase-go"
)

// Errors the transport maps onto its response codes.
var (
	// ErrUnavailable means the Supabase settings are incomplete, so no session
	// can be created or checked.
	ErrUnavailable = errors.New("auth is not configured")
	// ErrInvalidCredentials is deliberately generic: the caller must not learn
	// whether the email exists or the password was wrong.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrUnauthenticated means the token is missing, malformed, expired or not
	// issued for this project by Supabase.
	ErrUnauthenticated = errors.New("unauthenticated")
)

// User is the small identity the storefront needs. The Supabase user object
// carries much more; copying only these two fields keeps the HTTP answer stable.
type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// Session is the result of a successful sign-in. The access token is consumed
// by the HTTP layer to set a cookie and is never serialized to the client.
type Session struct {
	AccessToken string `json:"-"`
	ExpiresIn   int    `json:"expiresIn"`
	User        User   `json:"user"`
}

// Config is the Supabase contract the API needs. JWTSecret is optional: when it
// is empty, or the local signature does not match, the token is validated by
// Supabase Auth itself, which also supports asymmetric signing keys.
type Config struct {
	SupabaseURL     string
	SupabaseAnonKey string
	JWTSecret       string
	JWTAudience     string
	JWTIssuer       string
}

// Service is safe to share between requests. It keeps no Supabase session of
// its own: every sign-in creates a fresh client because supabase-go stores the
// current token inside the client and is not meant to serve several users.
type Service struct {
	supabaseURL     string
	supabaseAnonKey string
	jwtSecret       string
	audience        string
	issuer          string

	// getUser is the remote verification seam. Production points it at
	// verifyWithSupabase; tests replace it to avoid the network.
	getUser func(token string) (User, error)
}

// New validates the minimum configuration and builds the service. Missing URL
// or anon key is not a fatal process error: the catalogue API keeps working and
// only the auth endpoints answer unavailable.
func New(cfg Config) (*Service, error) {
	supabaseURL := strings.TrimRight(strings.TrimSpace(cfg.SupabaseURL), "/")
	anonKey := strings.TrimSpace(cfg.SupabaseAnonKey)
	if supabaseURL == "" || anonKey == "" {
		return nil, ErrUnavailable
	}

	audience := strings.TrimSpace(cfg.JWTAudience)
	if audience == "" {
		audience = "authenticated"
	}

	issuer := strings.TrimSpace(cfg.JWTIssuer)
	if issuer == "" {
		issuer = supabaseURL + "/auth/v1"
	}

	service := &Service{
		supabaseURL:     supabaseURL,
		supabaseAnonKey: anonKey,
		jwtSecret:       strings.TrimSpace(cfg.JWTSecret),
		audience:        audience,
		issuer:          issuer,
	}
	service.getUser = service.verifyWithSupabase
	return service, nil
}

// SignIn exchanges email and password for a Supabase session. A new client per
// call keeps one user's session from overwriting another's inside the mutable
// supabase-go client.
func (s *Service) SignIn(email, password string) (Session, error) {
	client, err := supabase.NewClient(s.supabaseURL, s.supabaseAnonKey, nil)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}

	session, err := client.SignInWithEmailPassword(email, password)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %v", ErrInvalidCredentials, err)
	}
	if session.AccessToken == "" {
		return Session{}, ErrInvalidCredentials
	}

	return Session{
		AccessToken: session.AccessToken,
		ExpiresIn:   session.ExpiresIn,
		User: User{
			ID:    session.User.ID.String(),
			Email: session.User.Email,
		},
	}, nil
}

// Verify turns a bearer token into the user it belongs to. Local HS256 is the
// fast path; a signature or algorithm mismatch falls back to Supabase Auth so a
// project with asymmetric signing keys (or a rotated legacy secret) still works.
func (s *Service) Verify(token string) (User, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return User{}, ErrUnauthenticated
	}

	if s.jwtSecret == "" {
		return s.getUser(token)
	}

	user, err := s.verifyHS256(token)
	if err == nil {
		return user, nil
	}
	if errors.Is(err, jwt.ErrTokenSignatureInvalid) || errors.Is(err, jwt.ErrTokenUnverifiable) {
		return s.getUser(token)
	}
	return User{}, err
}

type claims struct {
	Email string `json:"email"`
	Role  string `json:"role"`
	jwt.RegisteredClaims
}

func (s *Service) verifyHS256(token string) (User, error) {
	parsed := &claims{}
	validated, err := jwt.ParseWithClaims(
		token,
		parsed,
		func(*jwt.Token) (any, error) { return []byte(s.jwtSecret), nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuer(s.issuer),
		jwt.WithAudience(s.audience),
		jwt.WithLeeway(30*time.Second),
	)
	if err != nil {
		return User{}, fmt.Errorf("%w: %w", ErrUnauthenticated, err)
	}
	if !validated.Valid || parsed.Subject == "" || parsed.Role != "authenticated" {
		return User{}, ErrUnauthenticated
	}

	return User{ID: parsed.Subject, Email: parsed.Email}, nil
}

func (s *Service) verifyWithSupabase(token string) (User, error) {
	client, err := supabase.NewClient(s.supabaseURL, s.supabaseAnonKey, nil)
	if err != nil {
		return User{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}

	user, err := client.Auth.WithToken(token).GetUser()
	if err != nil {
		return User{}, fmt.Errorf("%w: %v", ErrUnauthenticated, err)
	}
	if user.Role != "authenticated" || user.ID == uuid.Nil {
		return User{}, ErrUnauthenticated
	}

	return User{ID: user.ID.String(), Email: user.Email}, nil
}
