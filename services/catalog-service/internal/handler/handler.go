package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"

	"github.com/teashop/catalog-service/internal/model"
	"github.com/teashop/catalog-service/internal/repository"
)

type Handler struct {
	repo      *repository.Repository
	jwtSecret []byte
}

func New(repo *repository.Repository, jwtSecret string) *Handler {
	return &Handler{repo: repo, jwtSecret: []byte(jwtSecret)}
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

func isStaff(claims *Claims) bool {
	return claims != nil && (claims.Role == "manager" || claims.Role == "admin")
}

// --- Categories ---

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.ListCategories(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list categories")
		return
	}
	if items == nil {
		items = []model.Category{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) GetCategory(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	item, err := h.repo.GetCategory(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "category not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get category")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if !isStaff(claims) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "manager or admin only")
		return
	}
	var req model.CategoryRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if errMsg := validateCategory(&req); errMsg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", errMsg)
		return
	}
	if req.ParentID != nil {
		if _, err := h.repo.GetCategory(r.Context(), *req.ParentID); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				writeError(w, http.StatusBadRequest, "PARENT_NOT_FOUND", "parent category not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to check parent category")
			return
		}
	}
	item, err := h.repo.CreateCategory(r.Context(), req)
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "SLUG_EXISTS", "category with this slug already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create category")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if !isStaff(claims) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "manager or admin only")
		return
	}
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	var req model.CategoryRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if errMsg := validateCategory(&req); errMsg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", errMsg)
		return
	}
	if req.ParentID != nil {
		if *req.ParentID == id {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "category cannot be its own parent")
			return
		}
		if _, err := h.repo.GetCategory(r.Context(), *req.ParentID); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				writeError(w, http.StatusBadRequest, "PARENT_NOT_FOUND", "parent category not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to check parent category")
			return
		}
	}
	// Check for a cycle in the category tree (A -> B -> A).
	if req.ParentID != nil && h.repo.WouldCycle(r.Context(), id, *req.ParentID) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "cannot set parent: cycle in category tree")
		return
	}
	item, err := h.repo.UpdateCategory(r.Context(), id, req)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "category not found")
			return
		}
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "SLUG_EXISTS", "category with this slug already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update category")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil || claims.Role != "admin" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "admin only")
		return
	}
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	if err := h.repo.DeleteCategory(r.Context(), id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "category not found")
			return
		}
		if isFKViolation(err) {
			writeError(w, http.StatusConflict, "CATEGORY_IN_USE", "category has child categories or products")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete category")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "category deleted"})
}

func validateCategory(req *model.CategoryRequest) string {
	req.Name = strings.TrimSpace(req.Name)
	req.Slug = strings.TrimSpace(strings.ToLower(req.Slug))
	if req.Name == "" || req.Slug == "" {
		return "name and slug are required"
	}
	return ""
}

// --- Products ---

func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	page, limit := parsePagination(r)
	offset := (page - 1) * limit
	claims := claimsFromContext(r.Context())
	filter := repository.ProductFilter{
		Search:     strings.TrimSpace(r.URL.Query().Get("search")),
		OnlyActive: r.URL.Query().Get("all") != "true" || !isStaff(claims),
		Limit:      limit,
		Offset:     offset,
	}
	if v := r.URL.Query().Get("category_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "category_id must be a positive integer")
			return
		}
		filter.CategoryID = &id
	}
	if v := r.URL.Query().Get("price_min"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "price_min must be a non-negative number")
			return
		}
		filter.MinPrice = &f
	}
	if v := r.URL.Query().Get("price_max"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "price_max must be a non-negative number")
			return
		}
		filter.MaxPrice = &f
	}

	items, total, err := h.repo.ListProducts(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list products")
		return
	}
	if items == nil {
		items = []model.Product{}
	}
	writeJSON(w, http.StatusOK, model.ListResponse[model.Product]{Items: items, Total: total, Page: page, Limit: limit})
}

func (h *Handler) GetProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	item, err := h.repo.GetProduct(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get product")
		return
	}
	// Deactivated products are hidden from guests/customers (but visible to a manager/admin carrying a token).
	if !item.IsActive && !isStaff(claimsFromContext(r.Context())) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if !isStaff(claims) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "manager or admin only")
		return
	}
	var req model.ProductRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if errMsg := validateProduct(&req); errMsg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", errMsg)
		return
	}
	if _, err := h.repo.GetCategory(r.Context(), req.CategoryID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "CATEGORY_NOT_FOUND", "category not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to check category")
		return
	}
	item, err := h.repo.CreateProduct(r.Context(), req)
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "SLUG_EXISTS", "product with this slug already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create product")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *Handler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if !isStaff(claims) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "manager or admin only")
		return
	}
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	var req model.ProductRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if errMsg := validateProduct(&req); errMsg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", errMsg)
		return
	}
	if _, err := h.repo.GetCategory(r.Context(), req.CategoryID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "CATEGORY_NOT_FOUND", "category not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to check category")
		return
	}
	item, err := h.repo.UpdateProduct(r.Context(), id, req)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
			return
		}
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, "SLUG_EXISTS", "product with this slug already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update product")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func validateProduct(req *model.ProductRequest) string {
	req.Name = strings.TrimSpace(req.Name)
	req.Slug = strings.TrimSpace(strings.ToLower(req.Slug))
	if req.Name == "" || req.Slug == "" {
		return "name and slug are required"
	}
	if req.CategoryID <= 0 {
		return "category_id is required"
	}
	if req.Price < 0 {
		return "price must be >= 0"
	}
	if req.StockQty < 0 || req.WeightG < 0 {
		return "stock_qty and weight_g must be >= 0"
	}
	return ""
}

func (h *Handler) UpdateStock(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if !isStaff(claims) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "manager or admin only")
		return
	}
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	var req model.StockUpdateRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if req.StockQty < 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "stock_qty must be >= 0")
		return
	}
	item, err := h.repo.UpdateStock(r.Context(), id, req.StockQty)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update stock")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if !isStaff(claims) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "manager or admin only")
		return
	}
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	if err := h.repo.DeleteProduct(r.Context(), id); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete product")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "product deleted"})
}

// ReserveStock is an internal endpoint for order-service: it atomically decreases stock.
// Returns 409 if the product is missing, inactive, or out of stock.
func (h *Handler) ReserveStock(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	var req struct {
		Quantity int `json:"quantity"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if req.Quantity <= 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "quantity must be positive")
		return
	}
	product, err := h.repo.DecreaseStock(r.Context(), id, req.Quantity)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusConflict, "OUT_OF_STOCK", "product not found, inactive or not enough stock")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to reserve stock")
		return
	}
	writeJSON(w, http.StatusOK, product)
}

// ReturnStock is an internal endpoint: it restores stock (for example, when an order is cancelled).
func (h *Handler) ReturnStock(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	var req struct {
		Quantity int `json:"quantity"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if req.Quantity <= 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "quantity must be positive")
		return
	}
	product, err := h.repo.IncreaseStock(r.Context(), id, req.Quantity)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to return stock")
		return
	}
	writeJSON(w, http.StatusOK, product)
}

// --- Auth middleware ---

// AuthMiddleware is optional authentication: if a token is present it is verified
// and the claims are available to the handler (for example, so a manager sees inactive products).
func (h *Handler) AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if strings.HasPrefix(auth, "Bearer ") {
			tokenStr := strings.TrimPrefix(auth, "Bearer ")
			claims := &Claims{}
			token, err := jwt.ParseWithClaims(tokenStr, claims, func(token *jwt.Token) (interface{}, error) {
				if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, jwt.ErrSignatureInvalid
				}
				return h.jwtSecret, nil
			})
			if err == nil && token.Valid && claims.Type == "access" {
				r = r.WithContext(context.WithValue(r.Context(), userCtxKey, claims))
			}
		}
		next.ServeHTTP(w, r)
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

// --- helpers ---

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

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "unique") || strings.Contains(msg, "2627") || strings.Contains(msg, "2601")
}

func isFKViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "foreign key") || strings.Contains(msg, "reference constraint") || strings.Contains(msg, "547")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}