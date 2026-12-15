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

	"github.com/teashop/order-service/internal/model"
	"github.com/teashop/order-service/internal/repository"
)

type Handler struct {
	repo              *repository.Repository
	jwtSecret         []byte
	cartServiceURL    string
	catalogServiceURL string
	httpClient        *http.Client
}

func New(repo *repository.Repository, jwtSecret, cartServiceURL, catalogServiceURL string) *Handler {
	return &Handler{
		repo:              repo,
		jwtSecret:         []byte(jwtSecret),
		cartServiceURL:    strings.TrimRight(cartServiceURL, "/"),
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

// normalizeDelivery trims and validates the delivery fields for a new order.
// The delivery method defaults to courier. Pickup orders do not need a postal
// address, so a friendly default label is stored; courier and express orders
// require a real address. It returns the cleaned address and method, or a
// user-facing (English) validation message when the input is not acceptable.
func normalizeDelivery(address, method string) (string, string, string) {
	address = strings.TrimSpace(address)
	method = strings.TrimSpace(strings.ToLower(method))
	if method == "" {
		method = model.DeliveryCourier
	}
	if !model.IsValidDeliveryMethod(method) {
		return "", "", "delivery_method must be courier, pickup or express"
	}
	if method == model.DeliveryPickup {
		if address == "" {
			address = "TeaShop store pickup"
		}
		return address, method, ""
	}
	if address == "" {
		return "", "", "delivery_address is required"
	}
	return address, method, ""
}
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	var req model.CreateOrderRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	addr, method, verr := normalizeDelivery(req.DeliveryAddress, req.DeliveryMethod)
	if verr != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", verr)
		return
	}
	req.DeliveryAddress = addr
	req.DeliveryMethod = method

	// Fetch the cart from cart-service (the /api/internal/... path is unavailable through the gateway).
	cart, err := h.fetchCart(r.Context(), claims.UserID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "CART_SERVICE_ERROR", "failed to fetch cart: "+err.Error())
		return
	}
	if len(cart.Items) == 0 {
		writeError(w, http.StatusBadRequest, "CART_EMPTY", "cart is empty")
		return
	}

	// Check the items against current catalog data, lock in prices and reserve stock.
	var reserved []reservedItem
	items := make([]repository.CreateOrderItem, 0, len(cart.Items))
	for _, it := range cart.Items {
		if it.Quantity <= 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("invalid quantity for product %d", it.ProductID))
			h.returnStock(r.Context(), reserved)
			return
		}
		p, err := h.fetchProduct(r.Context(), it.ProductID)
		if err != nil {
			if errors.Is(err, errProductNotFound) {
				writeError(w, http.StatusBadRequest, "PRODUCT_NOT_FOUND", fmt.Sprintf("product %d not found or inactive", it.ProductID))
			} else {
				writeError(w, http.StatusBadGateway, "CATALOG_SERVICE_ERROR", "failed to check product: "+err.Error())
			}
			h.returnStock(r.Context(), reserved)
			return
		}
		if !p.IsActive {
			writeError(w, http.StatusBadRequest, "PRODUCT_NOT_FOUND", fmt.Sprintf("product %d is not active", it.ProductID))
			h.returnStock(r.Context(), reserved)
			return
		}
		if err := h.reserveStock(r.Context(), it.ProductID, it.Quantity); err != nil {
			if errors.Is(err, errOutOfStock) {
				writeError(w, http.StatusConflict, "OUT_OF_STOCK", fmt.Sprintf("product %d is out of stock", it.ProductID))
			} else {
				writeError(w, http.StatusBadGateway, "CATALOG_SERVICE_ERROR", "failed to reserve stock: "+err.Error())
			}
			h.returnStock(r.Context(), reserved)
			return
		}
		reserved = append(reserved, reservedItem{productID: it.ProductID, quantity: it.Quantity})
		items = append(items, repository.CreateOrderItem{
			ProductID: it.ProductID,
			Quantity:  it.Quantity,
			UnitPrice: p.Price,
		})
	}

	order, err := h.repo.CreateOrder(r.Context(), claims.UserID, req.DeliveryAddress, req.DeliveryMethod, req.Comment, items)
	if err != nil {
		h.returnStock(r.Context(), reserved)
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create order: "+err.Error())
		return
	}

	// Clear the cart only after the order is created successfully.
	_ = h.clearCart(r.Context(), claims.UserID)

	writeJSON(w, http.StatusCreated, order)
}

func (h *Handler) ListOrders(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	page, limit := parsePagination(r)
	offset := (page - 1) * limit
	status := r.URL.Query().Get("status")
	if status != "" && !isValidStatus(status) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid status filter")
		return
	}

	var userID *int64
	if claims.Role == "customer" {
		userID = &claims.UserID
	} else if claims.Role != "manager" && claims.Role != "admin" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "forbidden")
		return
	}
	if claims.Role == "manager" || claims.Role == "admin" {
		if v := r.URL.Query().Get("user_id"); v != "" {
			id, err := strconv.ParseInt(v, 10, 64)
			if err != nil || id <= 0 {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "user_id must be a positive integer")
				return
			}
			userID = &id
		}
	}

	orders, total, err := h.repo.List(r.Context(), userID, status, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list orders")
		return
	}
	if orders == nil {
		orders = []model.Order{}
	}
	writeJSON(w, http.StatusOK, model.ListOrdersResponse{Items: orders, Total: total, Page: page, Limit: limit})
}

func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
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
	order, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "order not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get order")
		return
	}
	if claims.Role == "customer" && order.UserID != claims.UserID {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "you can view only your own orders")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (h *Handler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil || (claims.Role != "manager" && claims.Role != "admin") {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "manager or admin only")
		return
	}
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	var req model.UpdateStatusRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if !isValidStatus(req.Status) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid status")
		return
	}
	order, err := h.changeStatus(r.Context(), id, req.Status)
	if err != nil {
		h.writeRepoError(w, err, "failed to update status")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (h *Handler) CancelOrder(w http.ResponseWriter, r *http.Request) {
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
	order, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "order not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get order")
		return
	}
	if claims.Role == "customer" && order.UserID != claims.UserID {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "you can cancel only your own order")
		return
	}
	if order.Status != "new" && order.Status != "paid" {
		writeError(w, http.StatusConflict, "INVALID_STATUS", "order can be cancelled only in new or paid status")
		return
	}
	order, err = h.changeStatus(r.Context(), id, "cancelled")
	if err != nil {
		h.writeRepoError(w, err, "failed to cancel order")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

// changeStatus is the single place that changes an order status (handling transitions and stock return).
func (h *Handler) changeStatus(ctx context.Context, id int64, status string) (model.Order, error) {
	order, err := h.repo.GetByID(ctx, id)
	if err != nil {
		return model.Order{}, err
	}
	if order.Status == status {
		return order, nil
	}
	if !canTransition(order.Status, status) {
		return model.Order{}, errInvalidTransition
	}
	// Cancelling/reopening a cancelled order does not return the stock a second time.
	updated, err := h.repo.UpdateStatus(ctx, id, status)
	if err != nil {
		return model.Order{}, err
	}
	if status == "cancelled" {
		h.restoreStock(ctx, updated.Items)
	}
	return updated, nil
}

func (h *Handler) restoreStock(ctx context.Context, items []model.OrderItem) {
	for _, it := range items {
		body, _ := json.Marshal(map[string]int{"quantity": it.Quantity})
		url := fmt.Sprintf("%s/api/internal/products/%d/return", h.catalogServiceURL, it.ProductID)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(body)))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := h.httpClient.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}
}

// Internal endpoints (for payment-service / other services on the Docker network).
func (h *Handler) GetOrderInternal(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	order, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "order not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get order")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (h *Handler) UpdateStatusInternal(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	var req model.UpdateStatusRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if !isValidStatus(req.Status) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid status")
		return
	}
	order, err := h.changeStatus(r.Context(), id, req.Status)
	if err != nil {
		h.writeRepoError(w, err, "failed to update status")
		return
	}
	writeJSON(w, http.StatusOK, order)
}

var (
	errProductNotFound   = errors.New("product not found")
	errOutOfStock        = errors.New("out of stock")
	errInvalidTransition = errors.New("invalid status transition")
)

func (h *Handler) writeRepoError(w http.ResponseWriter, err error, fallback string) {
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "order not found")
		return
	}
	if errors.Is(err, errInvalidTransition) {
		writeError(w, http.StatusConflict, "INVALID_STATUS", "invalid status transition")
		return
	}
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
}

// canTransition describes the allowed order status transitions.
func canTransition(from, to string) bool {
	switch from {
	case "new":
		return to == "paid" || to == "cancelled"
	case "paid":
		return to == "processing" || to == "cancelled"
	case "processing":
		return to == "shipped"
	case "shipped":
		return to == "delivered"
	default:
		return false // delivered and cancelled are terminal statuses
	}
}

// --- service-to-service calls ---

func (h *Handler) fetchCart(ctx context.Context, userID int64) (model.CartResponse, error) {
	url := fmt.Sprintf("%s/api/internal/cart/items?user_id=%d", h.cartServiceURL, userID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return model.CartResponse{}, err
	}
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return model.CartResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return model.CartResponse{}, fmt.Errorf("cart service status %d", resp.StatusCode)
	}
	var cart model.CartResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&cart); err != nil {
		return model.CartResponse{}, err
	}
	return cart, nil
}

func (h *Handler) clearCart(ctx context.Context, userID int64) error {
	url := fmt.Sprintf("%s/api/internal/cart/clear?user_id=%d", h.cartServiceURL, userID)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return err
	}
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("cart service status %d", resp.StatusCode)
	}
	return nil
}

func (h *Handler) fetchProduct(ctx context.Context, productID int64) (model.ProductInfo, error) {
	url := fmt.Sprintf("%s/api/products/%d", h.catalogServiceURL, productID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return model.ProductInfo{}, err
	}
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return model.ProductInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return model.ProductInfo{}, errProductNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return model.ProductInfo{}, fmt.Errorf("catalog service status %d", resp.StatusCode)
	}
	var p model.ProductInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&p); err != nil {
		return model.ProductInfo{}, err
	}
	return p, nil
}

func (h *Handler) reserveStock(ctx context.Context, productID int64, quantity int) error {
	body, _ := json.Marshal(map[string]int{"quantity": quantity})
	url := fmt.Sprintf("%s/api/internal/products/%d/reserve", h.catalogServiceURL, productID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		return errOutOfStock
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("catalog service status %d", resp.StatusCode)
	}
	return nil
}

type reservedItem struct {
	productID int64
	quantity  int
}

func (h *Handler) returnStock(ctx context.Context, reserved []reservedItem) {
	for _, r := range reserved {
		body, _ := json.Marshal(map[string]int{"quantity": r.quantity})
		url := fmt.Sprintf("%s/api/internal/products/%d/return", h.catalogServiceURL, r.productID)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(body)))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := h.httpClient.Do(req)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}
}

func isValidStatus(s string) bool {
	switch s {
	case "new", "paid", "processing", "shipped", "delivered", "cancelled":
		return true
	default:
		return false
	}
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

func parsePagination(r *http.Request) (int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	return page, limit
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
