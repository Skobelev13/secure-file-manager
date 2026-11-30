package auth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"secure-file-manager/internal/database"
)

func TestRegisterAndAuthenticate(t *testing.T) {
	ctx := context.Background()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL is not set")
	}

	pool, err := database.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	repo := database.NewUserRepository(pool)
	service := NewUserService(repo)

	username := fmt.Sprintf("test_%d", time.Now().UnixNano())
	password := "StrongPassword123!"

	defer func() {
		_, _ = pool.Exec(
			ctx,
			"DELETE FROM users WHERE username = $1",
			username,
		)
	}()

	// 1. Проверяем регистрацию.
	user, err := service.Register(ctx, username, password)
	if err != nil {
		t.Fatalf("registration failed: %v", err)
	}

	if user.PasswordHash != "" {
		t.Fatal("password hash must not be returned")
	}

	if user.Username != username {
		t.Fatal("incorrect username")
	}

	// 2. Проверяем сохранение хеша в PostgreSQL.
	var storedHash string

	err = pool.QueryRow(
		ctx,
		"SELECT password_hash FROM users WHERE username = $1",
		username,
	).Scan(&storedHash)

	if err != nil {
		t.Fatalf("failed to get password hash: %v", err)
	}

	if storedHash == password {
		t.Fatal("password was stored without hashing")
	}

	if err := CheckPassword(password, storedHash); err != nil {
		t.Fatal("stored password hash is invalid")
	}

	// 3. Проверяем авторизацию.
	authenticated, err := service.Authenticate(
		ctx,
		username,
		password,
	)
	if err != nil {
		t.Fatalf("authentication failed: %v", err)
	}

	if authenticated.Username != username {
		t.Fatal("incorrect authenticated username")
	}

	if authenticated.PasswordHash != "" {
		t.Fatal("password hash must not be returned")
	}

	// 4. Проверяем неправильный пароль.
	_, err = service.Authenticate(
		ctx,
		username,
		"WrongPassword123!",
	)

	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("expected invalid credentials error")
	}
}
