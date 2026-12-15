package main

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/teashop/order-service/internal/config"
	"github.com/teashop/order-service/internal/database"
	"github.com/teashop/order-service/internal/handler"
	"github.com/teashop/order-service/internal/repository"
)

func main() {
	cfg := config.Load()
	db, err := database.Connect(cfg.DatabaseURL())
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer db.Close()

	repo := repository.New(db)
	h := handler.New(repo, cfg.JWTSecret, cfg.CartServiceURL, cfg.CatalogServiceURL)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"order-service"}`))
	})

	r.Route("/api", func(r chi.Router) {
		// Public part of orders (for an authenticated user).
		r.Group(func(r chi.Router) {
			r.Use(h.AuthMiddleware)
			r.Route("/orders", func(r chi.Router) {
				r.Post("/", h.CreateOrder)
				r.Get("/", h.ListOrders)
				r.Get("/{id}", h.GetOrder)
				r.Patch("/{id}/status", h.UpdateStatus)
				r.Post("/{id}/cancel", h.CancelOrder)
			})
		})

		// Internal endpoints for payment-service (not published through the gateway).
		r.Get("/internal/orders/{id}", h.GetOrderInternal)
		r.Patch("/internal/orders/{id}/status", h.UpdateStatusInternal)
	})

	addr := ":" + cfg.AppPort
	log.Printf("order-service listening on %s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}