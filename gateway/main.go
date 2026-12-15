package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/golang-jwt/jwt/v5"

	"github.com/teashop/gateway/config"
)

func main() {
	cfg := config.Load()

	userProxy := mustProxy(cfg.UserServiceURL)
	catalogProxy := mustProxy(cfg.CatalogServiceURL)
	cartProxy := mustProxy(cfg.CartServiceURL)
	orderProxy := mustProxy(cfg.OrderServiceURL)
	paymentProxy := mustProxy(cfg.PaymentServiceURL)
	reviewProxy := mustProxy(cfg.ReviewServiceURL)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(corsMiddleware)

	// Internal endpoints (/internal/...) must not be reachable from outside.
	// Middleware must be registered before the routes.
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if strings.Contains(req.URL.Path, "/internal") {
				writeJSON(w, http.StatusNotFound, `{"error":{"code":"NOT_FOUND","message":"not found"}}`)
				return
			}
			next.ServeHTTP(w, req)
		})
	})

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, `{"status":"ok","service":"api-gateway"}`)
	})

	// A single JWT check at the gateway for protected areas (defense-in-depth:
	// the services additionally verify the token and roles themselves).
	requireAuth := authMiddleware([]byte(cfg.JWTSecret))

	r.Route("/api", func(r chi.Router) {
		// Auth + users -> user-service
		r.Handle("/auth", userProxy)
		r.Handle("/auth/*", userProxy)
		r.With(requireAuth).Handle("/users", userProxy)
		r.With(requireAuth).Handle("/users/*", userProxy)

		// Categories -> catalog-service
		r.Handle("/categories", catalogProxy)
		r.Handle("/categories/*", catalogProxy)

		// Products: /api/products/{id}/reviews -> review-service, otherwise catalog-service
		r.HandleFunc("/products", catalogProxy.ServeHTTP)
		r.HandleFunc("/products/*", func(w http.ResponseWriter, req *http.Request) {
			if strings.Contains(req.URL.Path, "/reviews") {
				reviewProxy.ServeHTTP(w, req)
				return
			}
			catalogProxy.ServeHTTP(w, req)
		})

		// Cart -> cart-service (authenticated users only)
		r.With(requireAuth).Handle("/cart", cartProxy)
		r.With(requireAuth).Handle("/cart/*", cartProxy)

		// Orders: /api/orders/{id}/payment -> payment-service, otherwise order-service
		r.With(requireAuth).HandleFunc("/orders", orderProxy.ServeHTTP)
		r.With(requireAuth).HandleFunc("/orders/*", func(w http.ResponseWriter, req *http.Request) {
			if strings.HasSuffix(req.URL.Path, "/payment") {
				paymentProxy.ServeHTTP(w, req)
				return
			}
			orderProxy.ServeHTTP(w, req)
		})

		// Payments: the provider webhook is public (HMAC signature checked at the gateway); everything else requires auth.
		r.HandleFunc("/payments/webhook", paymentWebhookHandler(paymentProxy, []byte(cfg.JWTSecret)))

		// Helper endpoint for the demo shell: computes the webhook signature (acting as the payment provider).
		r.Post("/demo/sign", demoSignHandler([]byte(cfg.JWTSecret)))
		r.With(requireAuth).Handle("/payments", paymentProxy)
		r.With(requireAuth).Handle("/payments/*", paymentProxy)

		// Reviews -> review-service (GET is public; writes are checked by the service via JWT)
		r.Handle("/reviews", reviewProxy)
		r.Handle("/reviews/*", reviewProxy)
	})

	// Built-in web shell (demo) - static files and the SPA on every path except /api and /health;
	// a short JSON API index is served at /api.
	r.Handle("/*", webHandler())
	r.Get("/api", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, `{"name":"TeaShop API Gateway","health":"/health","ui":"/","services":["user-service","catalog-service","cart-service","order-service","payment-service","review-service"]}`)
	})

	addr := ":" + cfg.AppPort
	log.Printf("api-gateway listening on %s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}

// authMiddleware verifies the JWT (HS256) in the Authorization header.
func authMiddleware(secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := r.Header.Get("Authorization")
			if !strings.HasPrefix(auth, "Bearer ") {
				writeJSON(w, http.StatusUnauthorized, `{"error":{"code":"UNAUTHORIZED","message":"missing bearer token"}}`)
				return
			}
			tokenStr := strings.TrimPrefix(auth, "Bearer ")
			token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
				if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, jwt.ErrSignatureInvalid
				}
				return secret, nil
			})
			if err != nil || !token.Valid {
				writeJSON(w, http.StatusUnauthorized, `{"error":{"code":"INVALID_TOKEN","message":"invalid or expired token"}}`)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// corsMiddleware adds CORS headers for browser/Postman demos.
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func mustProxy(target string) *httputil.ReverseProxy {
	u, err := url.Parse(target)
	if err != nil {
		log.Fatalf("invalid proxy target %s: %v", target, err)
	}
	proxy := httputil.NewSingleHostReverseProxy(u)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.Header.Set("X-Forwarded-By", "teashop-gateway")
		if req.Header.Get("X-Forwarded-Host") == "" {
			req.Header.Set("X-Forwarded-Host", req.Host)
		}
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("proxy error: %s %s: %v", r.Method, r.URL.Path, err)
		writeJSON(w, http.StatusBadGateway, `{"error":{"code":"BAD_GATEWAY","message":"upstream service unavailable"}}`)
	}
	return proxy
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}