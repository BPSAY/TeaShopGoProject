package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/teashop/review-service/internal/model"
)

var ErrNotFound = errors.New("not found")
var ErrAlreadyExists = errors.New("review already exists")

type Repository struct {
	db *sql.DB
}

func New(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, rev model.Review) (model.Review, error) {
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO dbo.reviews (user_id, product_id, rating, comment)
		OUTPUT INSERTED.id, INSERTED.user_id, INSERTED.product_id, INSERTED.rating, INSERTED.comment, INSERTED.created_at
		VALUES (@p1, @p2, @p3, @p4)`,
		rev.UserID, rev.ProductID, rev.Rating, rev.Comment,
	).Scan(&rev.ID, &rev.UserID, &rev.ProductID, &rev.Rating, &rev.Comment, &rev.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return rev, ErrAlreadyExists
		}
		return rev, err
	}
	return rev, nil
}

func (r *Repository) ListByProduct(ctx context.Context, productID int64, limit, offset int) ([]model.Review, int, float64, error) {
	var total int
	var avg float64
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(AVG(CAST(rating AS FLOAT)), 0) FROM dbo.reviews WHERE product_id=@p1`, productID).
		Scan(&total, &avg)
	if err != nil {
		return nil, 0, 0, err
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, product_id, rating, comment, created_at
		FROM dbo.reviews WHERE product_id=@p1
		ORDER BY id DESC
		OFFSET @p2 ROWS FETCH NEXT @p3 ROWS ONLY`, productID, offset, limit)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()

	var items []model.Review
	for rows.Next() {
		var rev model.Review
		if err := rows.Scan(&rev.ID, &rev.UserID, &rev.ProductID, &rev.Rating, &rev.Comment, &rev.CreatedAt); err != nil {
			return nil, 0, 0, err
		}
		items = append(items, rev)
	}
	return items, total, avg, rows.Err()
}

func (r *Repository) GetByID(ctx context.Context, id int64) (model.Review, error) {
	var rev model.Review
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, product_id, rating, comment, created_at
		FROM dbo.reviews WHERE id=@p1`, id).
		Scan(&rev.ID, &rev.UserID, &rev.ProductID, &rev.Rating, &rev.Comment, &rev.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return rev, ErrNotFound
	}
	return rev, err
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM dbo.reviews WHERE id=@p1`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "unique") || strings.Contains(msg, "2627") || strings.Contains(msg, "2601")
}
