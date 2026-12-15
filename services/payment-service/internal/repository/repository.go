package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/teashop/payment-service/internal/model"
)

var ErrNotFound = errors.New("not found")

type Repository struct {
	db *sql.DB
}

func New(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) Create(ctx context.Context, p model.Payment) (model.Payment, error) {
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO dbo.payments (order_id, amount, method, status, transaction_id)
		OUTPUT INSERTED.id, INSERTED.order_id, INSERTED.amount, INSERTED.method, INSERTED.status, INSERTED.transaction_id, INSERTED.paid_at
		VALUES (@p1, @p2, @p3, @p4, @p5)`,
		p.OrderID, p.Amount, p.Method, p.Status, p.TransactionID,
	).Scan(&p.ID, &p.OrderID, &p.Amount, &p.Method, &p.Status, &p.TransactionID, &p.PaidAt)
	return p, err
}

func (r *Repository) GetByID(ctx context.Context, id int64) (model.Payment, error) {
	var p model.Payment
	err := r.db.QueryRowContext(ctx, `
		SELECT id, order_id, amount, method, status, transaction_id, paid_at
		FROM dbo.payments WHERE id=@p1`, id).
		Scan(&p.ID, &p.OrderID, &p.Amount, &p.Method, &p.Status, &p.TransactionID, &p.PaidAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (r *Repository) GetByOrderID(ctx context.Context, orderID int64) (model.Payment, error) {
	var p model.Payment
	err := r.db.QueryRowContext(ctx, `
		SELECT TOP 1 id, order_id, amount, method, status, transaction_id, paid_at
		FROM dbo.payments WHERE order_id=@p1 ORDER BY id DESC`, orderID).
		Scan(&p.ID, &p.OrderID, &p.Amount, &p.Method, &p.Status, &p.TransactionID, &p.PaidAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (r *Repository) GetByTransactionID(ctx context.Context, txID string) (model.Payment, error) {
	var p model.Payment
	err := r.db.QueryRowContext(ctx, `
		SELECT id, order_id, amount, method, status, transaction_id, paid_at
		FROM dbo.payments WHERE transaction_id=@p1`, txID).
		Scan(&p.ID, &p.OrderID, &p.Amount, &p.Method, &p.Status, &p.TransactionID, &p.PaidAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (r *Repository) MarkPaid(ctx context.Context, txID string) (model.Payment, error) {
	var p model.Payment
	err := r.db.QueryRowContext(ctx, `
		UPDATE dbo.payments
		SET status=N'paid', paid_at=SYSUTCDATETIME()
		OUTPUT INSERTED.id, INSERTED.order_id, INSERTED.amount, INSERTED.method, INSERTED.status, INSERTED.transaction_id, INSERTED.paid_at
		WHERE transaction_id=@p1`, txID).
		Scan(&p.ID, &p.OrderID, &p.Amount, &p.Method, &p.Status, &p.TransactionID, &p.PaidAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (r *Repository) MarkFailed(ctx context.Context, txID string) (model.Payment, error) {
	var p model.Payment
	err := r.db.QueryRowContext(ctx, `
		UPDATE dbo.payments
		SET status=N'failed'
		OUTPUT INSERTED.id, INSERTED.order_id, INSERTED.amount, INSERTED.method, INSERTED.status, INSERTED.transaction_id, INSERTED.paid_at
		WHERE transaction_id=@p1`, txID).
		Scan(&p.ID, &p.OrderID, &p.Amount, &p.Method, &p.Status, &p.TransactionID, &p.PaidAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// RevertToPending sets the payment back to pending (if the downstream service did not confirm payment).
func (r *Repository) RevertToPending(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE dbo.payments SET status=N'pending', paid_at=NULL WHERE id=@p1`, id)
	return err
}