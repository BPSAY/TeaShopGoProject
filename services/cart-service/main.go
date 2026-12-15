package main

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/teashop/cart-service/internal/config"
	"github.com/teashop/cart-service/internal/database"
	"github.com/teashop/cart-service/internal/handler"
	"github.com/teashop/cart-service/internal/repository"
)

func main() {
	cfg := config.Load()
	db, err := database.Connect(cfg.DatabaseURL())
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer db.Close()

	repo := repository.New(db)
	h := handler.New(repo, cfg.JWTSecret, cfg.CatalogServiceURL)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"cart-service"}`))
	})

	r.Route("/api", func(r chi.Router) {
		// Public part of the cart (for an authenticated user).
		r.Group(func(r chi.Router) {
			r.Use(h.AuthMiddleware)
			r.Route("/cart", func(r chi.Router) {
				r.Get("/", h.GetCart)
				r.Post("/items", h.AddItem)
				r.Patch("/items/{id}", h.UpdateItem)
				r.Delete("/items/{id}", h.DeleteItem)
				r.Delete("/", h.ClearCart)
			})
		})

		// Internal endpoints for order-service (not published through the gateway).
		r.Get("/internal/cart/items", h.GetCartInternal)
		r.Delete("/internal/cart/clear", h.ClearCartInternal)
	})

	addr := ":" + cfg.AppPort
	log.Printf("cart-service listening on %s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}