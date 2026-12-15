package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// signAccessToken builds an access token identical in shape to the ones that
// user-service issues (Claims includes user_id, role, email and type).
func signAccessToken(t *testing.T, secret string, typ string, exp time.Time) string {
	t.Helper()
	claims := Claims{
		UserID: 42,
		Role:   "customer",
		Email:  "cart-test@example.com",
		Type:   typ,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(exp),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return tok
}

// TestAddItemAuthValidToken verifies that a request carrying a valid access
// token is authorised and the user id reaches the handler via the request
// context (the flow "add item to cart" relies on).
func TestAddItemAuthValidToken(t *testing.T) {
	const secret = "super-secret-change-me"
	h := New(nil, secret, "")

	var gotUser int64
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c := claimsFromContext(r.Context()); c != nil {
			gotUser = c.UserID
		}
		w.WriteHeader(http.StatusOK)
	})
	handler := h.AuthMiddleware(next)

	req := httptest.NewRequest(http.MethodPost, "/api/cart/items", nil)
	req.Header.Set("Authorization", "Bearer "+signAccessToken(t, secret, "access", time.Now().Add(time.Hour)))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("valid token: got %d, want 200 (body=%s)", rr.Code, rr.Body.String())
	}
	if gotUser != 42 {
		t.Fatalf("user id in context = %d, want 42", gotUser)
	}
}

// TestAddItemAuthRejectsBadTokens verifies the security model: wrong secret,
// expired token, refresh token (not an access token) and missing header are all
// rejected with 401.
func TestAddItemAuthRejectsBadTokens(t *testing.T) {
	const secret = "super-secret-change-me"
	h := New(nil, secret, "")
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := h.AuthMiddleware(next)

	cases := map[string]string{
		"wrong-secret":  "Bearer " + signAccessToken(t, "dev-secret", "access", time.Now().Add(time.Hour)),
		"expired":       "Bearer " + signAccessToken(t, secret, "access", time.Now().Add(-time.Minute)),
		"refresh-token": "Bearer " + signAccessToken(t, secret, "refresh", time.Now().Add(time.Hour)),
		"missing":       "",
	}
	for name, header := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/cart/items", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401 (body=%s)", name, rr.Code, rr.Body.String())
		}
	}
}

// TestClaimsFromContextEmpty ensures a missing claim yields nil (used by every
// cart handler as a defensive check).
func TestClaimsFromContextEmpty(t *testing.T) {
	if claimsFromContext(context.Background()) != nil {
		t.Fatal("expected nil claims for empty context")
	}
}
