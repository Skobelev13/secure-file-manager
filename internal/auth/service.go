package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"secure-file-manager/internal/database"
)

var ErrInvalidCredentials = errors.New("invalid username or password")

// UserService реализует регистрацию и авторизацию.
type UserService struct {
	users *database.UserRepository
}

// NewUserService создаёт сервис пользователей.
func NewUserService(users *database.UserRepository) *UserService {
	return &UserService{users: users}
}

// Register регистрирует нового пользователя.
func (s *UserService) Register(
	ctx context.Context,
	username string,
	password string,
) (*database.User, error) {
	username = strings.TrimSpace(username)

	if username == "" || password == "" {
		return nil, errors.New("username and password are required")
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	user, err := s.users.CreateUser(
		ctx,
		username,
		hash,
		"user",
	)
	if err != nil {
		return nil, fmt.Errorf("register user: %w", err)
	}

	user.PasswordHash = ""

	return user, nil
}

// Authenticate проверяет данные пользователя.
func (s *UserService) Authenticate(
	ctx context.Context,
	username string,
	password string,
) (*database.User, error) {
	username = strings.TrimSpace(username)

	if username == "" || password == "" {
		return nil, ErrInvalidCredentials
	}

	user, err := s.users.GetUserByUsername(ctx, username)
	if errors.Is(err, database.ErrUserNotFound) {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("authenticate user: %w", err)
	}

	if CheckPassword(password, user.PasswordHash) != nil {
		return nil, ErrInvalidCredentials
	}

	user.PasswordHash = ""

	return user, nil
}
