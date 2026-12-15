package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/teashop/order-service/internal/model"
)

var ErrNotFound = errors.New("not found")

type Repository struct {
	db *sql.DB
}

func New(db *sql.DB) *Repository { return &Repository{db: db} }

type CreateOrderItem struct {
	ProductID int64
	Quantity  int
	UnitPrice float64
}

func (r *Repository) CreateOrder(ctx context.Context, userID int64, deliveryAddress, deliveryMethod, comment string, items []CreateOrderItem) (model.Order, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Order{}, err
	}
	defer tx.Rollback()

	var total float64
	for _, it := range items {
		total += float64(it.Quantity) * it.UnitPrice
	}

	var o model.Order
	err = tx.QueryRowContext(ctx, `
		INSERT INTO dbo.orders (user_id, status, total_price, delivery_address, delivery_method, comment)
		OUTPUT INSERTED.id, INSERTED.user_id, INSERTED.status, INSERTED.total_price, INSERTED.delivery_address, INSERTED.delivery_method, INSERTED.comment, INSERTED.created_at, INSERTED.updated_at
		VALUES (@p1, N'new', @p2, @p3, @p4, @p5)`,
		userID, total, deliveryAddress, deliveryMethod, comment,
	).Scan(&o.ID, &o.UserID, &o.Status, &o.TotalPrice, &o.DeliveryAddress, &o.DeliveryMethod, &o.Comment, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return model.Order{}, err
	}

	for _, it := range items {
		var oi model.OrderItem
		err = tx.QueryRowContext(ctx, `
			INSERT INTO dbo.order_items (order_id, product_id, quantity, unit_price)
			OUTPUT INSERTED.id, INSERTED.order_id, INSERTED.product_id, INSERTED.quantity, INSERTED.unit_price
			VALUES (@p1, @p2, @p3, @p4)`,
			o.ID, it.ProductID, it.Quantity, it.UnitPrice,
		).Scan(&oi.ID, &oi.OrderID, &oi.ProductID, &oi.Quantity, &oi.UnitPrice)
		if err != nil {
			return model.Order{}, err
		}
		oi.LineTotal = float64(oi.Quantity) * oi.UnitPrice
		o.Items = append(o.Items, oi)
	}

	if err := tx.Commit(); err != nil {
		return model.Order{}, err
	}
	return o, nil
}

// GetByID loads a single order together with its line items. The delivery_method
// column is selected and scanned in the same order so the response always
// carries the chosen delivery option.
func (r *Repository) GetByID(ctx context.Context, id int64) (model.Order, error) {
	var o model.Order
	err := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, status, total_price, delivery_address, delivery_method, comment, created_at, updated_at
		FROM dbo.orders WHERE id=@p1`, id,
	).Scan(&o.ID, &o.UserID, &o.Status, &o.TotalPrice, &o.DeliveryAddress, &o.DeliveryMethod, &o.Comment, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return o, ErrNotFound
	}
	if err != nil {
		return o, err
	}
	items, err := r.listItems(ctx, o.ID)
	if err != nil {
		return o, err
	}
	o.Items = items
	return o, nil
}

func (r *Repository) List(ctx context.Context, userID *int64, status string, limit, offset int) ([]model.Order, int, error) {
	where := "WHERE 1=1"
	args := []any{}
	if userID != nil {
		args = append(args, *userID)
		where += fmt.Sprintf(" AND user_id=@p%d", len(args))
	}
	if status != "" {
		args = append(args, status)
		where += fmt.Sprintf(" AND status=@p%d", len(args))
	}

	var total int
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM dbo.orders "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, offset, limit)
	query := fmt.Sprintf(`
		SELECT id, user_id, status, total_price, delivery_address, delivery_method, comment, created_at, updated_at
		FROM dbo.orders %s ORDER BY id DESC OFFSET @p%d ROWS FETCH NEXT @p%d ROWS ONLY`, where, len(args)-1, len(args))
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var orders []model.Order
	for rows.Next() {
		var o model.Order
		if err := rows.Scan(&o.ID, &o.UserID, &o.Status, &o.TotalPrice, &o.DeliveryAddress, &o.DeliveryMethod, &o.Comment, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, 0, err
		}
		orders = append(orders, o)
	}
	return orders, total, rows.Err()
}

func (r *Repository) UpdateStatus(ctx context.Context, id int64, status string) (model.Order, error) {
	var o model.Order
	err := r.db.QueryRowContext(ctx, `
		UPDATE dbo.orders
		SET status=@p1, updated_at=SYSUTCDATETIME()
		OUTPUT INSERTED.id, INSERTED.user_id, INSERTED.status, INSERTED.total_price, INSERTED.delivery_address, INSERTED.delivery_method, INSERTED.comment, INSERTED.created_at, INSERTED.updated_at
		WHERE id=@p2`,
		status, id,
	).Scan(&o.ID, &o.UserID, &o.Status, &o.TotalPrice, &o.DeliveryAddress, &o.DeliveryMethod, &o.Comment, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return o, ErrNotFound
	}
	if err != nil {
		return o, err
	}
	items, err := r.listItems(ctx, o.ID)
	if err != nil {
		return o, err
	}
	o.Items = items
	return o, nil
}

func (r *Repository) listItems(ctx context.Context, orderID int64) ([]model.OrderItem, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, order_id, product_id, quantity, unit_price
		FROM dbo.order_items WHERE order_id=@p1 ORDER BY id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []model.OrderItem
	for rows.Next() {
		var it model.OrderItem
		if err := rows.Scan(&it.ID, &it.OrderID, &it.ProductID, &it.Quantity, &it.UnitPrice); err != nil {
			return nil, err
		}
		it.LineTotal = float64(it.Quantity) * it.UnitPrice
		items = append(items, it)
	}
	return items, rows.Err()
}
