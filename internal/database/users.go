package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrUserNotFound = errors.New("user not found")

// User описывает пользователя системы.
type User struct {
	ID           int64
	Username     string
	PasswordHash string
	Role         string
	CreatedAt    time.Time
}

// UserRepository работает с пользователями в PostgreSQL.
type UserRepository struct {
	pool *pgxpool.Pool
}

// NewUserRepository создаёт репозиторий пользователей.
func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

// CreateUser создаёт нового пользователя.
func (r *UserRepository) CreateUser(
	ctx context.Context,
	username string,
	passwordHash string,
	role string,
) (*User, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("database pool is nil")
	}

	user := &User{}

	query := `
		INSERT INTO users (username, password_hash, role)
		VALUES ($1, $2, $3)
		RETURNING id, username, password_hash, role, created_at
	`

	err := r.pool.QueryRow(
		ctx,
		query,
		username,
		passwordHash,
		role,
	).Scan(
		&user.ID,
		&user.Username,
		&user.PasswordHash,
		&user.Role,
		&user.CreatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}

	return user, nil
}

// GetUserByUsername ищет пользователя по логину.
func (r *UserRepository) GetUserByUsername(
	ctx context.Context,
	username string,
) (*User, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("database pool is nil")
	}

	user := &User{}

	query := `
		SELECT id, username, password_hash, role, created_at
		FROM users
		WHERE username = $1
	`

	err := r.pool.QueryRow(
		ctx,
		query,
		username,
	).Scan(
		&user.ID,
		&user.Username,
		&user.PasswordHash,
		&user.Role,
		&user.CreatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}

	return user, nil
}
