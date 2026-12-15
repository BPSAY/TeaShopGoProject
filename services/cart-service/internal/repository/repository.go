package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/teashop/cart-service/internal/model"
)

var ErrNotFound = errors.New("not found")

type Repository struct {
	db *sql.DB
}

func New(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) GetByUser(ctx context.Context, userID int64) ([]model.CartItem, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, product_id, quantity, added_at
		FROM dbo.cart_items WHERE user_id=@p1 ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []model.CartItem
	for rows.Next() {
		var it model.CartItem
		if err := rows.Scan(&it.ID, &it.UserID, &it.ProductID, &it.Quantity, &it.AddedAt); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *Repository) AddItem(ctx context.Context, userID, productID int64, quantity int) (model.CartItem, error) {
	// Upsert: if item exists, increase quantity.
	var it model.CartItem
	err := r.db.QueryRowContext(ctx, `
		MERGE dbo.cart_items AS target
		USING (SELECT @p1 AS user_id, @p2 AS product_id, @p3 AS quantity) AS source
		ON target.user_id = source.user_id AND target.product_id = source.product_id
		WHEN MATCHED THEN
			UPDATE SET quantity = target.quantity + source.quantity
		WHEN NOT MATCHED THEN
			INSERT (user_id, product_id, quantity) VALUES (source.user_id, source.product_id, source.quantity)
		OUTPUT INSERTED.id, INSERTED.user_id, INSERTED.product_id, INSERTED.quantity, INSERTED.added_at;`,
		userID, productID, quantity,
	).Scan(&it.ID, &it.UserID, &it.ProductID, &it.Quantity, &it.AddedAt)
	return it, err
}

func (r *Repository) UpdateQuantity(ctx context.Context, userID, itemID int64, quantity int) (model.CartItem, error) {
	var it model.CartItem
	err := r.db.QueryRowContext(ctx, `
		UPDATE dbo.cart_items
		SET quantity=@p1
		OUTPUT INSERTED.id, INSERTED.user_id, INSERTED.product_id, INSERTED.quantity, INSERTED.added_at
		WHERE id=@p2 AND user_id=@p3`, quantity, itemID, userID,
	).Scan(&it.ID, &it.UserID, &it.ProductID, &it.Quantity, &it.AddedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return it, ErrNotFound
	}
	return it, err
}

func (r *Repository) DeleteItem(ctx context.Context, userID, itemID int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM dbo.cart_items WHERE id=@p1 AND user_id=@p2`, itemID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) Clear(ctx context.Context, userID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM dbo.cart_items WHERE user_id=@p1`, userID)
	return err
}
