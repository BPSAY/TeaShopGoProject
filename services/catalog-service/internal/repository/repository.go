package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/teashop/catalog-service/internal/model"
)

var ErrNotFound = errors.New("not found")

type Repository struct {
	db *sql.DB
}

func New(db *sql.DB) *Repository { return &Repository{db: db} }

// Categories

func (r *Repository) ListCategories(ctx context.Context) ([]model.Category, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, slug, description, parent_id FROM dbo.categories ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var res []model.Category
	for rows.Next() {
		var c model.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.ParentID); err != nil {
			return nil, err
		}
		res = append(res, c)
	}
	return res, rows.Err()
}

func (r *Repository) GetCategory(ctx context.Context, id int64) (model.Category, error) {
	var c model.Category
	err := r.db.QueryRowContext(ctx, `SELECT id, name, slug, description, parent_id FROM dbo.categories WHERE id=@p1`, id).
		Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.ParentID)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

func (r *Repository) CreateCategory(ctx context.Context, in model.CategoryRequest) (model.Category, error) {
	var c model.Category
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO dbo.categories (name, slug, description, parent_id)
		OUTPUT INSERTED.id, INSERTED.name, INSERTED.slug, INSERTED.description, INSERTED.parent_id
		VALUES (@p1, @p2, @p3, @p4)`,
		in.Name, in.Slug, in.Description, in.ParentID,
	).Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.ParentID)
	return c, err
}

func (r *Repository) UpdateCategory(ctx context.Context, id int64, in model.CategoryRequest) (model.Category, error) {
	var c model.Category
	err := r.db.QueryRowContext(ctx, `
		UPDATE dbo.categories
		SET name=@p1, slug=@p2, description=@p3, parent_id=@p4
		OUTPUT INSERTED.id, INSERTED.name, INSERTED.slug, INSERTED.description, INSERTED.parent_id
		WHERE id=@p5`,
		in.Name, in.Slug, in.Description, in.ParentID, id,
	).Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.ParentID)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

func (r *Repository) DeleteCategory(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM dbo.categories WHERE id=@p1`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Products

type ProductFilter struct {
	CategoryID *int64
	MinPrice   *float64
	MaxPrice   *float64
	Search     string
	OnlyActive bool
	Limit      int
	Offset     int
}

func (r *Repository) ListProducts(ctx context.Context, f ProductFilter) ([]model.Product, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if f.CategoryID != nil {
		args = append(args, *f.CategoryID)
		where = append(where, fmt.Sprintf("category_id = @p%d", len(args)))
	}
	if f.MinPrice != nil {
		args = append(args, *f.MinPrice)
		where = append(where, fmt.Sprintf("price >= @p%d", len(args)))
	}
	if f.MaxPrice != nil {
		args = append(args, *f.MaxPrice)
		where = append(where, fmt.Sprintf("price <= @p%d", len(args)))
	}
	if f.Search != "" {
		args = append(args, "%"+strings.ToLower(f.Search)+"%")
		idx := len(args)
		where = append(where, fmt.Sprintf("(LOWER(name) LIKE @p%d OR LOWER(description) LIKE @p%d)", idx, idx))
	}
	if f.OnlyActive {
		where = append(where, "is_active = 1")
	}

	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM dbo.products WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, f.Offset, f.Limit)
	query := fmt.Sprintf(`
		SELECT id, category_id, name, slug, description, price, stock_qty, weight_g, image_url, is_active, created_at
		FROM dbo.products
		WHERE %s
		ORDER BY id DESC
		OFFSET @p%d ROWS FETCH NEXT @p%d ROWS ONLY`, whereSQL, len(args)-1, len(args))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var res []model.Product
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.Price, &p.StockQty, &p.WeightG, &p.ImageURL, &p.IsActive, &p.CreatedAt); err != nil {
			return nil, 0, err
		}
		res = append(res, p)
	}
	return res, total, rows.Err()
}

func (r *Repository) GetProduct(ctx context.Context, id int64) (model.Product, error) {
	var p model.Product
	err := r.db.QueryRowContext(ctx, `
		SELECT id, category_id, name, slug, description, price, stock_qty, weight_g, image_url, is_active, created_at
		FROM dbo.products WHERE id=@p1`, id).
		Scan(&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.Price, &p.StockQty, &p.WeightG, &p.ImageURL, &p.IsActive, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (r *Repository) CreateProduct(ctx context.Context, in model.ProductRequest) (model.Product, error) {
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	var p model.Product
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO dbo.products (category_id, name, slug, description, price, stock_qty, weight_g, image_url, is_active)
		OUTPUT INSERTED.id, INSERTED.category_id, INSERTED.name, INSERTED.slug, INSERTED.description, INSERTED.price, INSERTED.stock_qty, INSERTED.weight_g, INSERTED.image_url, INSERTED.is_active, INSERTED.created_at
		VALUES (@p1, @p2, @p3, @p4, @p5, @p6, @p7, @p8, @p9)`,
		in.CategoryID, in.Name, in.Slug, in.Description, in.Price, in.StockQty, in.WeightG, in.ImageURL, isActive,
	).Scan(&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.Price, &p.StockQty, &p.WeightG, &p.ImageURL, &p.IsActive, &p.CreatedAt)
	return p, err
}

func (r *Repository) UpdateProduct(ctx context.Context, id int64, in model.ProductRequest) (model.Product, error) {
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	var p model.Product
	err := r.db.QueryRowContext(ctx, `
		UPDATE dbo.products
		SET category_id=@p1, name=@p2, slug=@p3, description=@p4, price=@p5, stock_qty=@p6, weight_g=@p7, image_url=@p8, is_active=@p9
		OUTPUT INSERTED.id, INSERTED.category_id, INSERTED.name, INSERTED.slug, INSERTED.description, INSERTED.price, INSERTED.stock_qty, INSERTED.weight_g, INSERTED.image_url, INSERTED.is_active, INSERTED.created_at
		WHERE id=@p10`,
		in.CategoryID, in.Name, in.Slug, in.Description, in.Price, in.StockQty, in.WeightG, in.ImageURL, isActive, id,
	).Scan(&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.Price, &p.StockQty, &p.WeightG, &p.ImageURL, &p.IsActive, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (r *Repository) UpdateStock(ctx context.Context, id int64, stockQty int) (model.Product, error) {
	var p model.Product
	err := r.db.QueryRowContext(ctx, `
		UPDATE dbo.products
		SET stock_qty=@p1
		OUTPUT INSERTED.id, INSERTED.category_id, INSERTED.name, INSERTED.slug, INSERTED.description, INSERTED.price, INSERTED.stock_qty, INSERTED.weight_g, INSERTED.image_url, INSERTED.is_active, INSERTED.created_at
		WHERE id=@p2`,
		stockQty, id,
	).Scan(&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.Price, &p.StockQty, &p.WeightG, &p.ImageURL, &p.IsActive, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (r *Repository) DeleteProduct(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM dbo.products WHERE id=@p1`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// WouldCycle reports whether setting parentID for category id would create a cycle in the tree.
func (r *Repository) WouldCycle(ctx context.Context, id, parentID int64) bool {
	// Walk up from parentID through the parents: if we meet id, there would be a cycle.
	cur := parentID
	for i := 0; i < 1000; i++ {
		if cur == id {
			return true
		}
		var next sql.NullInt64
		if err := r.db.QueryRowContext(ctx, `SELECT parent_id FROM dbo.categories WHERE id=@p1`, cur).Scan(&next); err != nil {
			return false
		}
		if !next.Valid {
			return false
		}
		cur = next.Int64
	}
	return true
}

// DecreaseStock atomically decreases the stock of an active product (never below zero).
func (r *Repository) DecreaseStock(ctx context.Context, id int64, quantity int) (model.Product, error) {
	var p model.Product
	err := r.db.QueryRowContext(ctx, `
		UPDATE dbo.products
		SET stock_qty = stock_qty - @p1
		OUTPUT INSERTED.id, INSERTED.category_id, INSERTED.name, INSERTED.slug, INSERTED.description, INSERTED.price, INSERTED.stock_qty, INSERTED.weight_g, INSERTED.image_url, INSERTED.is_active, INSERTED.created_at
		WHERE id=@p2 AND is_active=1 AND stock_qty >= @p1`,
		quantity, id,
	).Scan(&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.Price, &p.StockQty, &p.WeightG, &p.ImageURL, &p.IsActive, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// IncreaseStock restores a product's stock (order cancellation and the like).
func (r *Repository) IncreaseStock(ctx context.Context, id int64, quantity int) (model.Product, error) {
	var p model.Product
	err := r.db.QueryRowContext(ctx, `
		UPDATE dbo.products
		SET stock_qty = stock_qty + @p1
		OUTPUT INSERTED.id, INSERTED.category_id, INSERTED.name, INSERTED.slug, INSERTED.description, INSERTED.price, INSERTED.stock_qty, INSERTED.weight_g, INSERTED.image_url, INSERTED.is_active, INSERTED.created_at
		WHERE id=@p2`,
		quantity, id,
	).Scan(&p.ID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.Price, &p.StockQty, &p.WeightG, &p.ImageURL, &p.IsActive, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}