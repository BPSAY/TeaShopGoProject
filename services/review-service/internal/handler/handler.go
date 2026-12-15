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

	"github.com/teashop/review-service/internal/model"
	"github.com/teashop/review-service/internal/repository"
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

func (h *Handler) ListByProduct(w http.ResponseWriter, r *http.Request) {
	productID, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid product id")
		return
	}
	page, limit := parsePagination(r)
	offset := (page - 1) * limit

	items, total, avg, err := h.repo.ListByProduct(r.Context(), productID, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list reviews")
		return
	}
	if items == nil {
		items = []model.Review{}
	}
	writeJSON(w, http.StatusOK, model.ListReviewsResponse{
		Items:         items,
		Total:         total,
		Page:          page,
		Limit:         limit,
		AverageRating: avg,
	})
}

func (h *Handler) CreateReview(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	if claims.Role != "customer" && claims.Role != "admin" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "only customers can leave reviews")
		return
	}
	productID, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid product id")
		return
	}
	var req model.CreateReviewRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid JSON body")
		return
	}
	if req.Rating < 1 || req.Rating > 5 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "rating must be between 1 and 5")
		return
	}
	// Verify that the product exists and is active (a call to catalog-service).
	if err := h.checkProduct(r.Context(), productID); err != nil {
		if errors.Is(err, errProductNotFound) {
			writeError(w, http.StatusNotFound, "PRODUCT_NOT_FOUND", "product not found")
			return
		}
		writeError(w, http.StatusBadGateway, "CATALOG_SERVICE_ERROR", "failed to validate product: "+err.Error())
		return
	}
	rev := model.Review{
		UserID:    claims.UserID,
		ProductID: productID,
		Rating:    req.Rating,
		Comment:   strings.TrimSpace(req.Comment),
	}
	created, err := h.repo.Create(r.Context(), rev)
	if err != nil {
		if errors.Is(err, repository.ErrAlreadyExists) {
			writeError(w, http.StatusConflict, "REVIEW_EXISTS", "you have already reviewed this product")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create review")
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) DeleteReview(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "unauthorized")
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid id")
		return
	}
	rev, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "review not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get review")
		return
	}
	if claims.Role != "admin" && claims.UserID != rev.UserID {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "you can delete only your own review")
		return
	}
	if err := h.repo.Delete(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete review")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "review deleted"})
}

var errProductNotFound = errors.New("product not found")

func (h *Handler) checkProduct(ctx context.Context, productID int64) error {
	url := fmt.Sprintf("%s/api/products/%d", h.catalogServiceURL, productID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errProductNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("catalog service status %d", resp.StatusCode)
	}
	var p struct {
		IsActive bool `json:"is_active"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&p); err != nil {
		return err
	}
	if !p.IsActive {
		return errProductNotFound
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