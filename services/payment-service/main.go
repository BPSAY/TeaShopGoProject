package main

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/teashop/payment-service/internal/config"
	"github.com/teashop/payment-service/internal/database"
	"github.com/teashop/payment-service/internal/handler"
	"github.com/teashop/payment-service/internal/repository"
)

func main() {
	cfg := config.Load()
	db, err := database.Connect(cfg.DatabaseURL())
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer db.Close()

	repo := repository.New(db)
	h := handler.New(repo, cfg.JWTSecret, cfg.OrderServiceURL)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"payment-service"}`))
	})

	r.Route("/api", func(r chi.Router) {
		// Webhook from the payment provider (no JWT, but the signature is verified).
		r.Post("/payments/webhook", h.Webhook)

		r.Group(func(r chi.Router) {
			r.Use(h.AuthMiddleware)
			r.Post("/payments", h.CreatePayment)
			r.Get("/payments/{id}", h.GetPayment)
			r.Get("/orders/{id}/payment", h.GetPaymentByOrder)
		})
	})

	addr := ":" + cfg.AppPort
	log.Printf("payment-service listening on %s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatal(err)
	}
}