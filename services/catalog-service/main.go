package main

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/teashop/catalog-service/internal/config"
	"github.com/teashop/catalog-service/internal/database"
	"github.com/teashop/catalog-service/internal/handler"
	"github.com/teashop/catalog-service/internal/repository"
)

func main() {
	cfg := config.Load()
	db, err := database.Connect(cfg.DatabaseURL())
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer db.Close()

	repo := repository.New(db)
	h := handler.New(repo, cfg.JWTSecret)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"catalog-service"}`))
	})

	r.Route("/api", func(r chi.Router) {
		// Public GETs (with optional auth: managers/admins see inactive products).
		r.Group(func(r chi.Router) {
			r.Use(h.AuthMiddleware)
			r.Get("/categories", h.ListCategories)
			r.Get("/categories/{id}", h.GetCategory)
			r.Get("/products", h.ListProducts)
			r.Get("/products/{id}", h.GetProduct)

			r.Group(func(r chi.Router) {
				r.Post("/categories", h.CreateCategory)
				r.Put("/categories/{id}", h.UpdateCategory)
				r.Delete("/categories/{id}", h.DeleteCategory)

				r.Post("/products", h.CreateProduct)
				r.Put("/products/{id}", h.UpdateProduct)
				r.Patch("/products/{id}/stock", h.UpdateStock)
				r.Delete("/products/{id}", h.DeleteProduct)
			})
		})

		// Internal endpoints for order-service (not published through the gateway).
		r.Post("/internal/products/{id}/reserve", h.ReserveStock)
		r.Post("/internal/products/{id}/return", h.ReturnStock)
	})

	addr := ":" + cfg.AppPort
	log.Printf("catalog-service listening on %s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}