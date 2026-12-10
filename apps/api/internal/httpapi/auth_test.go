package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pclaptop/api/internal/auth"
)

type fakeAuthenticator struct {
	signInSession auth.Session
	signInErr     error
	verifyUser    auth.User
	verifyErr     error

	lastEmail    string
	lastPassword string
	lastToken    string
}

func (f *fakeAuthenticator) SignIn(email, password string) (auth.Session, error) {
	f.lastEmail = email
	f.lastPassword = password
	return f.signInSession, f.signInErr
}

func (f *fakeAuthenticator) Verify(token string) (auth.User, error) {
	f.lastToken = token
	return f.verifyUser, f.verifyErr
}

func newAuthTestHandler(authenticator Authenticator) http.Handler {
	return New(seededStore(), Config{
		Logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
		AllowedOrigins:   []string{testOrigin},
		Auth:             authenticator,
		AuthCookieName:   "pcl_session",
		AuthCookieSecure: false,
	})
}

func doJSON(t *testing.T, h http.Handler, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func cookieByName(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("expected cookie %q, got %v", name, rec.Header().Values("Set-Cookie"))
	return nil
}

func TestLoginSetsAnHttpOnlySessionCookie(t *testing.T) {
	fake := &fakeAuthenticator{
		signInSession: auth.Session{
			AccessToken: "access-token",
			ExpiresIn:   3600,
			User:        auth.User{ID: "user-1", Email: "user@example.com"},
		},
	}
	h := newAuthTestHandler(fake)

	rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/login",
		`{"email":"user@example.com","password":"secret"}`,
		map[string]string{"Content-Type": "application/json", "Origin": testOrigin},
	)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if fake.lastEmail != "user@example.com" || fake.lastPassword != "secret" {
		t.Fatalf("unexpected credentials %q/%q", fake.lastEmail, fake.lastPassword)
	}

	body := decodeBody[struct {
		Data auth.User `json:"data"`
	}](t, rec)
	if body.Data.ID != "user-1" || body.Data.Email != "user@example.com" {
		t.Fatalf("unexpected body %+v", body)
	}

	cookie := cookieByName(t, rec, "pcl_session")
	if cookie.Value != "access-token" {
		t.Fatalf("unexpected cookie value %q", cookie.Value)
	}
	if !cookie.HttpOnly {
		t.Fatal("the session cookie must be HttpOnly")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected SameSite %v", cookie.SameSite)
	}
	if cookie.MaxAge != 3600 {
		t.Fatalf("unexpected MaxAge %d", cookie.MaxAge)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("expected CORS credentials, got %q", got)
	}
}

func TestLoginRejectsBadCredentials(t *testing.T) {
	h := newAuthTestHandler(&fakeAuthenticator{signInErr: auth.ErrInvalidCredentials})
	rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/login",
		`{"email":"user@example.com","password":"wrong"}`,
		map[string]string{"Content-Type": "application/json"},
	)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
	if body := decodeBody[errorEnvelope](t, rec); body.Error.Code != "invalid_credentials" {
		t.Fatalf("unexpected error %+v", body.Error)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("a rejected login must not set a cookie")
	}
}

func TestLoginReportsUnavailableAuth(t *testing.T) {
	t.Run("nil authenticator", func(t *testing.T) {
		h := newAuthTestHandler(nil)
		rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/login",
			`{"email":"user@example.com","password":"secret"}`,
			map[string]string{"Content-Type": "application/json"},
		)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
		if body := decodeBody[errorEnvelope](t, rec); body.Error.Code != "auth_unavailable" {
			t.Fatalf("unexpected error %+v", body.Error)
		}
	})

	t.Run("service unavailable", func(t *testing.T) {
		h := newAuthTestHandler(&fakeAuthenticator{signInErr: auth.ErrUnavailable})
		rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/login",
			`{"email":"user@example.com","password":"secret"}`,
			map[string]string{"Content-Type": "application/json"},
		)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
	})
}

func TestLoginValidatesTheBody(t *testing.T) {
	h := newAuthTestHandler(&fakeAuthenticator{})
	cases := map[string]struct {
		body        string
		contentType string
		want        int
		code        string
	}{
		"missing email":     {`{"password":"secret"}`, "application/json", http.StatusBadRequest, "invalid_body"},
		"missing password":  {`{"email":"user@example.com"}`, "application/json", http.StatusBadRequest, "invalid_body"},
		"blank email":       {`{"email":"   ","password":"secret"}`, "application/json", http.StatusBadRequest, "invalid_body"},
		"unknown field":     {`{"email":"user@example.com","password":"secret","admin":true}`, "application/json", http.StatusBadRequest, "invalid_body"},
		"wrong media type":  {`{"email":"user@example.com","password":"secret"}`, "text/plain", http.StatusUnsupportedMediaType, "unsupported_media_type"},
		"empty body":        {``, "application/json", http.StatusBadRequest, "invalid_body"},
		"non-json document": {`not json`, "application/json", http.StatusBadRequest, "invalid_body"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/login", tc.body,
				map[string]string{"Content-Type": tc.contentType},
			)
			if rec.Code != tc.want {
				t.Fatalf("expected %d, got %d: %s", tc.want, rec.Code, rec.Body.String())
			}
			if body := decodeBody[errorEnvelope](t, rec); body.Error.Code != tc.code {
				t.Fatalf("unexpected error %+v", body.Error)
			}
		})
	}
}

func TestMeReturnsTheUserFromTheCookie(t *testing.T) {
	fake := &fakeAuthenticator{
		verifyUser: auth.User{ID: "user-1", Email: "user@example.com"},
	}
	h := newAuthTestHandler(fake)

	rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", "",
		map[string]string{"Cookie": "pcl_session=access-token"},
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if fake.lastToken != "access-token" {
		t.Fatalf("unexpected token %q", fake.lastToken)
	}

	body := decodeBody[struct {
		Data auth.User `json:"data"`
	}](t, rec)
	if body.Data.ID != "user-1" {
		t.Fatalf("unexpected body %+v", body)
	}
}

func TestMeAcceptsABearerToken(t *testing.T) {
	fake := &fakeAuthenticator{
		verifyUser: auth.User{ID: "user-1", Email: "user@example.com"},
	}
	h := newAuthTestHandler(fake)

	rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", "",
		map[string]string{"Authorization": "Bearer access-token"},
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if fake.lastToken != "access-token" {
		t.Fatalf("unexpected token %q", fake.lastToken)
	}
}

func TestMeRejectsMissingOrInvalidSessions(t *testing.T) {
	t.Run("missing session", func(t *testing.T) {
		h := newAuthTestHandler(&fakeAuthenticator{})
		rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", "", nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
		if body := decodeBody[errorEnvelope](t, rec); body.Error.Code != "unauthenticated" {
			t.Fatalf("unexpected error %+v", body.Error)
		}
	})

	t.Run("invalid session", func(t *testing.T) {
		h := newAuthTestHandler(&fakeAuthenticator{verifyErr: auth.ErrUnauthenticated})
		rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", "",
			map[string]string{"Cookie": "pcl_session=bogus"},
		)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("auth unavailable", func(t *testing.T) {
		h := newAuthTestHandler(nil)
		rec := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", "",
			map[string]string{"Cookie": "pcl_session=access-token"},
		)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
	})
}

func TestLogoutClearsTheCookie(t *testing.T) {
	h := newAuthTestHandler(&fakeAuthenticator{})
	rec := doJSON(t, h, http.MethodPost, "/api/v1/auth/logout", "", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}

	cookie := cookieByName(t, rec, "pcl_session")
	if cookie.Value != "" {
		t.Fatalf("expected an empty cookie, got %q", cookie.Value)
	}
	if cookie.MaxAge != -1 {
		t.Fatalf("expected MaxAge -1, got %d", cookie.MaxAge)
	}
}

func TestAuthRoutesRejectWrongMethods(t *testing.T) {
	h := newAuthTestHandler(&fakeAuthenticator{})
	cases := []struct {
		target string
		allow  string
	}{
		{"/api/v1/auth/login", "POST"},
		{"/api/v1/auth/me", "GET"},
		{"/api/v1/auth/logout", "POST"},
	}
	for _, tc := range cases {
		t.Run(tc.target, func(t *testing.T) {
			rec := doJSON(t, h, http.MethodPut, tc.target, "", nil)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("expected 405, got %d", rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != tc.allow {
				t.Fatalf("expected Allow %q, got %q", tc.allow, got)
			}
		})
	}
}

func TestAuthPreflightAllowsCredentialsAndAuthorization(t *testing.T) {
	h := newAuthTestHandler(&fakeAuthenticator{})
	rec := doJSON(t, h, http.MethodOptions, "/api/v1/auth/login", "",
		map[string]string{
			"Origin":                         testOrigin,
			"Access-Control-Request-Method":  "POST",
			"Access-Control-Request-Headers": "content-type, authorization",
		},
	)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Fatalf("unexpected origin %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("expected credentials header, got %q", got)
	}
	headers := rec.Header().Get("Access-Control-Allow-Headers")
	if !strings.Contains(headers, "Content-Type") || !strings.Contains(headers, "Authorization") {
		t.Fatalf("unexpected allow-headers %q", headers)
	}
}
