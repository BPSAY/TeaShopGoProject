package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// makeToken builds an HS256 access token the same way user-service does.
func makeToken(t *testing.T, secret string, exp time.Time) string {
	t.Helper()
	claims := jwt.MapClaims{
		"user_id": 1,
		"role":    "customer",
		"email":   "test@example.com",
		"type":    "access",
		"exp":     exp.Unix(),
		"iat":     time.Now().Unix(),
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return tok
}

func doRequest(h http.Handler, authHeader string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/cart/items", nil)
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

// TestAuthMiddlewareValidToken ensures a token signed with the configured secret
// passes the gateway's JWT check and reaches the next handler (this is the cart
// "add item" path that previously failed with "invalid or expired token").
func TestAuthMiddlewareValidToken(t *testing.T) {
	secret := []byte("super-secret-change-me")
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := authMiddleware(secret)(next)

	tok := makeToken(t, string(secret), time.Now().Add(time.Hour))
	rr := doRequest(h, "Bearer "+tok)
	if rr.Code != http.StatusOK {
		t.Fatalf("valid token: got %d, want 200 (body=%s)", rr.Code, rr.Body.String())
	}
}

// TestAuthMiddlewareRejectsInvalidExpiredAndMissing covers the negative paths:
// a token signed with a different secret, an expired token, a missing header,
// and an "alg: none" token must all be rejected with 401.
func TestAuthMiddlewareRejectsInvalidExpiredAndMissing(t *testing.T) {
	secret := []byte("super-secret-change-me")
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := authMiddleware(secret)(next)

	// Token signed with a different secret (the classic mismatch bug).
	wrong := makeToken(t, "dev-secret", time.Now().Add(time.Hour))
	// Expired token.
	expired := makeToken(t, string(secret), time.Now().Add(-time.Minute))
	// alg:none token.
	noneClaims := jwt.MapClaims{"user_id": 1, "type": "access", "exp": time.Now().Add(time.Hour).Unix()}
	noneTok, err := jwt.NewWithClaims(jwt.SigningMethodNone, noneClaims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign none token: %v", err)
	}

	cases := map[string]string{
		"wrong-secret": "Bearer " + wrong,
		"expired":      "Bearer " + expired,
		"alg-none":     "Bearer " + noneTok,
		"missing":      "",
		"not-bearer":   "Token " + makeToken(t, string(secret), time.Now().Add(time.Hour)),
	}
	for name, header := range cases {
		rr := doRequest(h, header)
		if rr.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401 (body=%s)", name, rr.Code, rr.Body.String())
		}
	}
}
