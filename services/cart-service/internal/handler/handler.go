package handler

import (
	"context"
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

	"github.com/teashop/cart-service/internal/model"
	"github.com/teashop/cart-service/internal/repository"
)

type Handler struct {
	repo              *repository.Repository
	jwtSecret         []byte
	catalogServiceURL string
	httpClient        *http.Client
}

func New(repo *repository.Repository, jwtSecret, catalogServiceURL string) *Handler {
	return &Handler{
		repo:              repo,
		jwtSecret:         []byte(jwtSecret),
		catalogServiceURL: strings.TrimRight(catalogServiceURL, "/"),
		httpClient:        &http.Client{Timeout: 5 * time.Second},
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

func (h *Handler) GetCart(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	items, err := h.repo.GetByUser(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get cart")
		return
	}
	if items == nil {
		items = []model.CartItem{}
	}
	enriched, total := h.enrichItems(r.Context(), items)
	writeJSON(w, http.StatusOK, model.CartResponse{Items: enriched, Total: total})
}

func (h *Handler) AddItem(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	var req model.AddItemRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if req.ProductID <= 0 || req.Quantity <= 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "product_id and quantity must be positive")
		return
	}
	product, err := h.fetchProduct(r.Context(), req.ProductID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "PRODUCT_INVALID", err.Error())
		return
	}
	if !product.IsActive {
		writeError(w, http.StatusBadRequest, "PRODUCT_INVALID", "product is not active")
		return
	}

	item, err := h.repo.AddItem(r.Context(), claims.UserID, req.ProductID, req.Quantity)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to add item")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *Handler) UpdateItem(w http.ResponseWriter, r *http.Request) {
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
	var req model.UpdateItemRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if req.Quantity <= 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "quantity must be positive")
		return
	}
	item, err := h.repo.UpdateQuantity(r.Context(), claims.UserID, id, req.Quantity)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "cart item not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update item")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) DeleteItem(w http.ResponseWriter, r *http.Request) {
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
	if err := h.repo.DeleteItem(r.Context(), claims.UserID, id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "cart item not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete item")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "item removed"})
}

func (h *Handler) ClearCart(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	if err := h.repo.Clear(r.Context(), claims.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to clear cart")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "cart cleared"})
}

// Internal endpoints (used by order-service inside the service network).
func (h *Handler) GetCartInternal(w http.ResponseWriter, r *http.Request) {
	userID, err := strconv.ParseInt(r.URL.Query().Get("user_id"), 10, 64)
	if err != nil || userID <= 0 {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "user_id is required")
		return
	}
	items, err := h.repo.GetByUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get cart")
		return
	}
	if items == nil {
		items = []model.CartItem{}
	}
	enriched, total := h.enrichItems(r.Context(), items)
	writeJSON(w, http.StatusOK, model.CartResponse{Items: enriched, Total: total})
}

func (h *Handler) ClearCartInternal(w http.ResponseWriter, r *http.Request) {
	userID, err := strconv.ParseInt(r.URL.Query().Get("user_id"), 10, 64)
	if err != nil || userID <= 0 {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "user_id is required")
		return
	}
	if err := h.repo.Clear(r.Context(), userID); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to clear cart")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "cart cleared"})
}

func (h *Handler) fetchProduct(ctx context.Context, productID int64) (model.ProductInfo, error) {
	url := fmt.Sprintf("%s/api/products/%d", h.catalogServiceURL, productID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return model.ProductInfo{}, err
	}
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return model.ProductInfo{}, fmt.Errorf("catalog service unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return model.ProductInfo{}, fmt.Errorf("product not found")
	}
	if resp.StatusCode != http.StatusOK {
		return model.ProductInfo{}, fmt.Errorf("failed to validate product")
	}
	var p model.ProductInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&p); err != nil {
		return model.ProductInfo{}, fmt.Errorf("failed to validate product")
	}
	return p, nil
}

func (h *Handler) enrichItems(ctx context.Context, items []model.CartItem) ([]model.CartItem, float64) {
	var total float64
	for i := range items {
		p, err := h.fetchProduct(ctx, items[i].ProductID)
		if err != nil {
			continue
		}
		items[i].ProductName = p.Name
		items[i].Price = p.Price
		items[i].LineTotal = p.Price * float64(items[i].Quantity)
		total += items[i].LineTotal
	}
	return items, total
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