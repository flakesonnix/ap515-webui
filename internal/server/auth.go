// Package server provides HTTP handlers for the AP515 web UI.
package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"
)

// TokenOK reports whether r presents the expected bearer token.
//
// If token is empty, authentication is disabled and TokenOK always
// returns true. Otherwise the token may be presented either in the
// X-AP515-Token header or as an Authorization: Bearer credential.
//
// The presented and expected values are compared in constant time by
// comparing their SHA-256 sums with crypto/subtle, avoiding both a
// length leak and a ConstantTimeCompare length-mismatch panic.
//
// The token is never logged. The frontend keeps it in sessionStorage
// only (never localStorage or cookies).
func TokenOK(r *http.Request, token string) bool {
	if token == "" {
		return true
	}
	if r == nil {
		return false
	}

	if presented := strings.TrimSpace(r.Header.Get("X-AP515-Token")); presented != "" {
		if tokenEqual(presented, token) {
			return true
		}
	}

	if auth := r.Header.Get("Authorization"); len(auth) > len("Bearer ") && strings.EqualFold(auth[:len("Bearer ")], "Bearer ") {
		if presented := strings.TrimSpace(auth[len("Bearer "):]); presented != "" && tokenEqual(presented, token) {
			return true
		}
	}

	return false
}

// tokenEqual compares presented and expected in constant time via
// their SHA-256 sums, so ConstantTimeCompare always sees equal-length
// inputs.
func tokenEqual(presented, expected string) bool {
	presentedSum := sha256.Sum256([]byte(presented))
	expectedSum := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(presentedSum[:], expectedSum[:]) == 1
}

// RequireToken wraps next with an optional bearer-token guard.
//
// If token is empty, next is returned unchanged and no authentication
// is required. Otherwise requests for which TokenOK reports false are
// rejected with 401, a WWW-Authenticate: Bearer header, and a JSON body
// {"error":"unauthorized"}.
//
// Deployment normally puts Caddy+ldap-guard in front; this token is
// defense-in-depth / direct-bind protection. The token is never
// logged; the frontend keeps it in sessionStorage only.
func RequireToken(next http.Handler, token string) http.Handler {
	if token == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !TokenOK(r, token) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}
