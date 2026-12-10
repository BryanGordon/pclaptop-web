package auth

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testSupabaseURL = "https://project.supabase.co"
	testJWTSecret   = "test-jwt-secret"
	testIssuer      = testSupabaseURL + "/auth/v1"
	testAudience    = "authenticated"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	svc, err := New(Config{
		SupabaseURL:     testSupabaseURL,
		SupabaseAnonKey: "anon-key",
		JWTSecret:       testJWTSecret,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

func signToken(t *testing.T, secret string, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("signing token: %v", err)
	}
	return signed
}

func validClaims() jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{
		"sub":   "3f1a2b3c-4d5e-6f70-8192-a3b4c5d6e7f8",
		"email": "user@example.com",
		"role":  "authenticated",
		"aud":   testAudience,
		"iss":   testIssuer,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
}

func TestNewRequiresSupabaseURLAndKey(t *testing.T) {
	if _, err := New(Config{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}

func TestVerifyAcceptsAValidHS256Token(t *testing.T) {
	svc := newTestService(t)
	user, err := svc.Verify(signToken(t, testJWTSecret, validClaims()))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if user.ID != "3f1a2b3c-4d5e-6f70-8192-a3b4c5d6e7f8" || user.Email != "user@example.com" {
		t.Fatalf("unexpected user %+v", user)
	}
}

func TestVerifyRejectsAnExpiredTokenWithoutCallingSupabase(t *testing.T) {
	svc := newTestService(t)
	called := false
	svc.getUser = func(string) (User, error) {
		called = true
		return User{}, nil
	}

	claims := validClaims()
	claims["exp"] = time.Now().Add(-time.Minute).Unix()

	_, err := svc.Verify(signToken(t, testJWTSecret, claims))
	if !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated, got %v", err)
	}
	if called {
		t.Fatal("expired token must not reach Supabase")
	}
}

func TestVerifyRejectsWrongAudienceAndIssuerWithoutCallingSupabase(t *testing.T) {
	cases := map[string]func(jwt.MapClaims){
		"audience": func(claims jwt.MapClaims) { claims["aud"] = "other" },
		"issuer":   func(claims jwt.MapClaims) { claims["iss"] = "https://other.example/auth/v1" },
	}

	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			svc := newTestService(t)
			called := false
			svc.getUser = func(string) (User, error) {
				called = true
				return User{}, nil
			}

			claims := validClaims()
			mutate(claims)

			_, err := svc.Verify(signToken(t, testJWTSecret, claims))
			if !errors.Is(err, ErrUnauthenticated) {
				t.Fatalf("expected ErrUnauthenticated, got %v", err)
			}
			if called {
				t.Fatal("a token with the wrong claims must not reach Supabase")
			}
		})
	}
}

func TestVerifyRejectsATokenForAnotherRole(t *testing.T) {
	svc := newTestService(t)
	claims := validClaims()
	claims["role"] = "anon"

	_, err := svc.Verify(signToken(t, testJWTSecret, claims))
	if !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated, got %v", err)
	}
}

func TestVerifyFallsBackToSupabaseWhenTheLocalSignatureDoesNotMatch(t *testing.T) {
	svc := newTestService(t)
	called := false
	svc.getUser = func(token string) (User, error) {
		called = true
		if token == "" {
			t.Fatal("expected a token")
		}
		return User{ID: "remote-user", Email: "remote@example.com"}, nil
	}

	user, err := svc.Verify(signToken(t, "another-secret", validClaims()))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !called {
		t.Fatal("expected the Supabase fallback to run")
	}
	if user.ID != "remote-user" || user.Email != "remote@example.com" {
		t.Fatalf("unexpected user %+v", user)
	}
}

func TestVerifyUsesSupabaseWhenNoJWTSecretIsConfigured(t *testing.T) {
	svc, err := New(Config{
		SupabaseURL:     testSupabaseURL,
		SupabaseAnonKey: "anon-key",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	called := false
	svc.getUser = func(string) (User, error) {
		called = true
		return User{ID: "remote-user", Email: "remote@example.com"}, nil
	}

	user, err := svc.Verify("opaque-token")
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !called {
		t.Fatal("expected the Supabase verifier to run")
	}
	if user.ID != "remote-user" {
		t.Fatalf("unexpected user %+v", user)
	}
}

func TestVerifyRejectsAnEmptyToken(t *testing.T) {
	svc := newTestService(t)
	svc.getUser = func(string) (User, error) {
		t.Fatal("empty token must not reach Supabase")
		return User{}, nil
	}

	if _, err := svc.Verify("   "); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated, got %v", err)
	}
}

func TestSignInUsesSupabase(t *testing.T) {
	var path, grant string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		grant = r.URL.Query().Get("grant_type")
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{
			"access_token": "access-token",
			"refresh_token": "refresh-token",
			"token_type": "bearer",
			"expires_in": 3600,
			"expires_at": 0,
			"user": {
				"id": "3f1a2b3c-4d5e-6f70-8192-a3b4c5d6e7f8",
				"aud": "authenticated",
				"role": "authenticated",
				"email": "user@example.com"
			}
		}`)
	}))
	defer server.Close()

	svc, err := New(Config{
		SupabaseURL:     server.URL,
		SupabaseAnonKey: "anon-key",
		JWTSecret:       testJWTSecret,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	session, err := svc.SignIn("user@example.com", "secret")
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	if path != "/auth/v1/token" || grant != "password" {
		t.Fatalf("unexpected Supabase request %s?grant_type=%s", path, grant)
	}
	if session.AccessToken != "access-token" || session.ExpiresIn != 3600 {
		t.Fatalf("unexpected session %+v", session)
	}
	if session.User.ID != "3f1a2b3c-4d5e-6f70-8192-a3b4c5d6e7f8" || session.User.Email != "user@example.com" {
		t.Fatalf("unexpected user %+v", session.User)
	}
}

func TestSignInMapsSupabaseRejectionToInvalidCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"invalid_grant","error_description":"Invalid login credentials"}`, http.StatusBadRequest)
	}))
	defer server.Close()

	svc, err := New(Config{
		SupabaseURL:     server.URL,
		SupabaseAnonKey: "anon-key",
		JWTSecret:       testJWTSecret,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := svc.SignIn("user@example.com", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
}
