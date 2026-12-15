package main

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/teashop/review-service/internal/config"
	"github.com/teashop/review-service/internal/database"
	"github.com/teashop/review-service/internal/handler"
	"github.com/teashop/review-service/internal/repository"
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
		_, _ = w.Write([]byte(`{"status":"ok","service":"review-service"}`))
	})

	r.Route("/api", func(r chi.Router) {
		r.Get("/products/{id}/reviews", h.ListByProduct)
		r.Group(func(r chi.Router) {
			r.Use(h.AuthMiddleware)
			r.Post("/products/{id}/reviews", h.CreateReview)
			r.Delete("/reviews/{id}", h.DeleteReview)
		})
	})

	addr := ":" + cfg.AppPort
	log.Printf("review-service listening on %s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}
