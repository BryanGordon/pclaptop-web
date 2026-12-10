package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"pclaptop/api/internal/auth"
)

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// login exchanges email and password for a Supabase session and stores the
// access token in an HttpOnly cookie. The token never reaches JavaScript.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		allowMethods(w, http.MethodPost)
		return
	}
	if s.auth == nil {
		writeError(w, http.StatusServiceUnavailable, codeAuthUnavailable, "authentication is not available")
		return
	}

	body, ok := readJSONBody(w, r)
	if !ok {
		return
	}
	input, err := decodeJSON[loginRequest](body)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidBody, "the body must contain email and password")
		return
	}

	email := strings.TrimSpace(input.Email)
	if email == "" || input.Password == "" {
		writeError(w, http.StatusBadRequest, codeInvalidBody, "email and password are required")
		return
	}

	session, err := s.auth.SignIn(email, input.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidCredentials):
			s.log.Warn("login rejected", "error", err)
			writeError(w, http.StatusUnauthorized, codeInvalidCredentials, "invalid email or password")
		case errors.Is(err, auth.ErrUnavailable):
			s.log.Error("auth unavailable", "error", err)
			writeError(w, http.StatusServiceUnavailable, codeAuthUnavailable, "authentication is not available")
		default:
			s.internalError(w, r, err)
		}
		return
	}

	s.setSessionCookie(w, session.AccessToken, session.ExpiresIn)
	writeJSON(w, http.StatusOK, itemResponse[auth.User]{Data: session.User})
}

// me validates the session on every protected page load. It accepts the cookie
// the login set, and a bearer token for clients that prefer the header.
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	if !allowGet(w, r) {
		return
	}
	if s.auth == nil {
		writeError(w, http.StatusServiceUnavailable, codeAuthUnavailable, "authentication is not available")
		return
	}

	token := s.tokenFromRequest(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, codeUnauthenticated, "a valid session is required")
		return
	}

	user, err := s.auth.Verify(token)
	if err != nil {
		if errors.Is(err, auth.ErrUnavailable) {
			s.log.Error("auth unavailable", "error", err)
			writeError(w, http.StatusServiceUnavailable, codeAuthUnavailable, "authentication is not available")
			return
		}
		writeError(w, http.StatusUnauthorized, codeUnauthenticated, "a valid session is required")
		return
	}

	writeJSON(w, http.StatusOK, itemResponse[auth.User]{Data: user})
}

// logout is idempotent: it clears the cookie even when the token is already
// invalid. A stateless JWT remains valid until it expires, but the browser no
// longer carries it.
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		allowMethods(w, http.MethodPost)
		return
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) tokenFromRequest(r *http.Request) string {
	if header := strings.TrimSpace(r.Header.Get("Authorization")); header != "" {
		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			return ""
		}
		return strings.TrimSpace(parts[1])
	}

	cookie, err := r.Cookie(s.authCookieName)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(cookie.Value)
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expiresIn int) {
	maxAge := expiresIn
	if maxAge <= 0 {
		maxAge = 3600
	}

	http.SetCookie(w, &http.Cookie{
		Name:     s.authCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.authCookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.authCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.authCookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
	})
}
