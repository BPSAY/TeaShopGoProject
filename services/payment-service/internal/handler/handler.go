package handler

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"

	"github.com/teashop/payment-service/internal/model"
	"github.com/teashop/payment-service/internal/repository"
)

type Handler struct {
	repo            *repository.Repository
	jwtSecret       []byte
	orderServiceURL string
	httpClient      *http.Client
}

func New(repo *repository.Repository, jwtSecret, orderServiceURL string) *Handler {
	return &Handler{
		repo:            repo,
		jwtSecret:       []byte(jwtSecret),
		orderServiceURL: strings.TrimRight(orderServiceURL, "/"),
		httpClient:      &http.Client{Timeout: 5 * time.Second},
	}
}

type ctxKey string

const userCtxKey ctxKey = "user"

type Claims struct {
	UserID int64  `json:"user_id"`
	Role   string `json:"role"`
	Email  string `json:"email"`
	Type   string `json:"type"`
	jwt.RegisteredClaims
}

func (h *Handler) CreatePayment(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	var req model.CreatePaymentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if req.OrderID <= 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "order_id is required")
		return
	}
	switch req.Method {
	case "card", "sbp", "cash_on_delivery":
	default:
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "method must be card, sbp or cash_on_delivery")
		return
	}

	order, err := h.fetchOrder(r.Context(), req.OrderID)
	if err != nil {
		if errors.Is(err, errOrderNotFound) {
			writeError(w, http.StatusNotFound, "ORDER_NOT_FOUND", "order not found")
			return
		}
		writeError(w, http.StatusBadGateway, "ORDER_SERVICE_ERROR", "failed to fetch order: "+err.Error())
		return
	}
	if claims.Role != "admin" && order.UserID != claims.UserID {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "not your order")
		return
	}
	if order.Status != "new" {
		writeError(w, http.StatusConflict, "INVALID_ORDER_STATUS", "order must be in new status to create payment")
		return
	}
	if existing, err := h.repo.GetByOrderID(r.Context(), req.OrderID); err == nil && existing.Status == "pending" {
		// Return the already-created pending payment to avoid duplicates.
		writeJSON(w, http.StatusOK, existing)
		return
	}

	txID := fmt.Sprintf("tx_%d_%d", req.OrderID, time.Now().UnixNano())
	payment, err := h.repo.Create(r.Context(), model.Payment{
		OrderID:       req.OrderID,
		Amount:        order.TotalPrice,
		Method:        req.Method,
		Status:        "pending",
		TransactionID: txID,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create payment")
		return
	}

	payment.PaymentURL = fmt.Sprintf("https://pay.teashop.local/checkout/%s", txID)
	writeJSON(w, http.StatusCreated, payment)
}

func (h *Handler) GetPayment(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	p, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "payment not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get payment")
		return
	}
	if ok, status := h.checkPaymentAccess(r.Context(), claims, p.OrderID); !ok {
		writeError(w, status.status, status.code, status.message)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *Handler) GetPaymentByOrder(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	orderID, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid order id")
		return
	}
	if ok, e := h.checkPaymentAccess(r.Context(), claims, orderID); !ok {
		writeError(w, e.status, e.code, e.message)
		return
	}
	p, err := h.repo.GetByOrderID(r.Context(), orderID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "payment not found for order")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get payment")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

type httpErr struct {
	status  int
	code    string
	message string
}

// checkPaymentAccess: a customer may view only payments for their own orders;
// ownership is determined via order-service (payment_db has no user_id).
func (h *Handler) checkPaymentAccess(ctx context.Context, claims *Claims, orderID int64) (bool, httpErr) {
	if claims.Role == "manager" || claims.Role == "admin" {
		return true, httpErr{}
	}
	order, err := h.fetchOrder(ctx, orderID)
	if err != nil {
		if errors.Is(err, errOrderNotFound) {
			return false, httpErr{http.StatusNotFound, "ORDER_NOT_FOUND", "order not found"}
		}
		return false, httpErr{http.StatusBadGateway, "ORDER_SERVICE_ERROR", "failed to verify order ownership"}
	}
	if order.UserID != claims.UserID {
		return false, httpErr{http.StatusForbidden, "FORBIDDEN", "not your payment"}
	}
	return true, httpErr{}
}

// Webhook is a payment-provider notification. The signature is verified as HMAC-SHA256
// over "transaction_id|order_id|amount|status" with PROVIDER_WEBHOOK_SECRET (defaults to JWT_SECRET).
func (h *Handler) Webhook(w http.ResponseWriter, r *http.Request) {
	var req model.WebhookRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if req.TransactionID == "" || req.Status == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "transaction_id and status are required")
		return
	}
	if req.Status != "paid" && req.Status != "failed" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "status must be paid or failed")
		return
	}
	if !verifyWebhookSignature(h.jwtSecret, req) {
		writeError(w, http.StatusUnauthorized, "INVALID_SIGNATURE", "invalid webhook signature")
		return
	}

	existing, err := h.repo.GetByTransactionID(r.Context(), req.TransactionID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "payment not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get payment")
		return
	}
	if existing.OrderID != req.OrderID || existing.Amount != req.Amount {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "order_id or amount does not match the payment")
		return
	}
	// Idempotency: a repeated webhook for an already-processed payment returns the current state.
	if existing.Status == "paid" || existing.Status == "failed" || existing.Status == "refunded" {
		writeJSON(w, http.StatusOK, map[string]any{"message": "already processed", "payment": existing})
		return
	}

	var payment model.Payment
	switch req.Status {
	case "paid":
		payment, err = h.repo.MarkPaid(r.Context(), req.TransactionID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				writeError(w, http.StatusNotFound, "NOT_FOUND", "payment not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to mark paid")
			return
		}
		// Notify order-service that the order moved to paid.
		if err := h.updateOrderStatus(r.Context(), payment.OrderID, "paid"); err != nil {
			// Revert the payment to pending so the provider retries the webhook.
			_ = h.repo.RevertToPending(r.Context(), payment.ID)
			writeError(w, http.StatusBadGateway, "ORDER_SERVICE_ERROR", "failed to update order status: "+err.Error())
			return
		}
	case "failed":
		payment, err = h.repo.MarkFailed(r.Context(), req.TransactionID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				writeError(w, http.StatusNotFound, "NOT_FOUND", "payment not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to mark failed")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "ok", "payment": payment})
}

func verifyWebhookSignature(secret []byte, req model.WebhookRequest) bool {
	payload := fmt.Sprintf("%s|%d|%.2f|%s", req.TransactionID, req.OrderID, req.Amount, req.Status)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(payload))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(strings.ToLower(req.Signature)), []byte(expected))
}

func (h *Handler) fetchOrder(ctx context.Context, orderID int64) (model.OrderInfo, error) {
	url := fmt.Sprintf("%s/api/internal/orders/%d", h.orderServiceURL, orderID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return model.OrderInfo{}, err
	}
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return model.OrderInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return model.OrderInfo{}, errOrderNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return model.OrderInfo{}, fmt.Errorf("order service status %d", resp.StatusCode)
	}
	var o model.OrderInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&o); err != nil {
		return model.OrderInfo{}, err
	}
	return o, nil
}

var errOrderNotFound = errors.New("order not found")

func (h *Handler) updateOrderStatus(ctx context.Context, orderID int64, status string) error {
	url := fmt.Sprintf("%s/api/internal/orders/%d/status", h.orderServiceURL, orderID)
	body, _ := json.Marshal(map[string]string{"status": status})
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, url, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusConflict {
		return fmt.Errorf("order service status %d", resp.StatusCode)
	}
	return nil
}

// --- middleware & helpers ---

func (h *Handler) AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing bearer token")
			return
		}
		tokenStr := strings.TrimPrefix(auth, "Bearer ")
		claims := &Claims{}
		token, err := jwt.ParseWithClaims(tokenStr, claims, func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return h.jwtSecret, nil
		})
		if err != nil || !token.Valid || claims.Type != "access" {
			writeError(w, http.StatusUnauthorized, "INVALID_TOKEN", "invalid or expired token")
			return
		}
		ctx := context.WithValue(r.Context(), userCtxKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func claimsFromContext(ctx context.Context) *Claims {
	v := ctx.Value(userCtxKey)
	if v == nil {
		return nil
	}
	claims, _ := v.(*Claims)
	return claims
}

func parseID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func decodeJSON(r *http.Request, dst any) error {
	body := http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}