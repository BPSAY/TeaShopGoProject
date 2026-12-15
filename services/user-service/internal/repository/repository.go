package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/teashop/user-service/internal/model"
)

var ErrNotFound = errors.New("not found")

type Repository struct {
	db *sql.DB
}

func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateUser(ctx context.Context, u model.User) (model.User, error) {
	query := `
		INSERT INTO dbo.users (email, password_hash, full_name, phone, role)
		OUTPUT INSERTED.id, INSERTED.email, INSERTED.password_hash, INSERTED.full_name, INSERTED.phone, INSERTED.role, INSERTED.created_at
		VALUES (@p1, @p2, @p3, @p4, @p5)`
	err := r.db.QueryRowContext(ctx, query, u.Email, u.PasswordHash, u.FullName, u.Phone, u.Role).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt)
	if err != nil {
		return model.User{}, err
	}
	return u, nil
}

func (r *Repository) GetByEmail(ctx context.Context, email string) (model.User, error) {
	query := `SELECT id, email, password_hash, full_name, phone, role, created_at FROM dbo.users WHERE email=@p1`
	var u model.User
	err := r.db.QueryRowContext(ctx, query, email).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, ErrNotFound
	}
	return u, err
}

func (r *Repository) GetByID(ctx context.Context, id int64) (model.User, error) {
	query := `SELECT id, email, password_hash, full_name, phone, role, created_at FROM dbo.users WHERE id=@p1`
	var u model.User
	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, ErrNotFound
	}
	return u, err
}

func (r *Repository) List(ctx context.Context, role string, limit, offset int) ([]model.User, int, error) {
	args := []any{}
	where := ""
	if role != "" {
		args = append(args, role)
		where = "WHERE role = @p1"
	}

	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM dbo.users %s", where)
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, offset, limit)
	query := fmt.Sprintf(`
		SELECT id, email, password_hash, full_name, phone, role, created_at
		FROM dbo.users %s
		ORDER BY id DESC
		OFFSET @p%d ROWS FETCH NEXT @p%d ROWS ONLY`, where, len(args)-1, len(args))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var users []model.User
	for rows.Next() {
		var u model.User
		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt); err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}
	return users, total, rows.Err()
}

func (r *Repository) UpdateUser(ctx context.Context, id int64, fullName, phone, passwordHash *string) (model.User, error) {
	sets := []string{}
	args := []any{}
	idx := 1
	if fullName != nil {
		sets = append(sets, fmt.Sprintf("full_name=@p%d", idx))
		args = append(args, *fullName)
		idx++
	}
	if phone != nil {
		sets = append(sets, fmt.Sprintf("phone=@p%d", idx))
		args = append(args, *phone)
		idx++
	}
	if passwordHash != nil {
		sets = append(sets, fmt.Sprintf("password_hash=@p%d", idx))
		args = append(args, *passwordHash)
		idx++
	}
	if len(sets) == 0 {
		return r.GetByID(ctx, id)
	}
	args = append(args, id)
	query := fmt.Sprintf(`
		UPDATE dbo.users SET %s
		OUTPUT INSERTED.id, INSERTED.email, INSERTED.password_hash, INSERTED.full_name, INSERTED.phone, INSERTED.role, INSERTED.created_at
		WHERE id=@p%d`,
		strings.Join(sets, ", "), idx)

	var u model.User
	err := r.db.QueryRowContext(ctx, query, args...).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, ErrNotFound
	}
	return u, err
}

func (r *Repository) UpdateRole(ctx context.Context, id int64, role string) (model.User, error) {
	query := `
		UPDATE dbo.users SET role=@p1
		OUTPUT INSERTED.id, INSERTED.email, INSERTED.password_hash, INSERTED.full_name, INSERTED.phone, INSERTED.role, INSERTED.created_at
		WHERE id=@p2`
	var u model.User
	err := r.db.QueryRowContext(ctx, query, role, id).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, ErrNotFound
	}
	return u, err
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM dbo.users WHERE id=@p1`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
