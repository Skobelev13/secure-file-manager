package auth

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// HashPassword создаёт хеш пароля.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(
		[]byte(password),
		bcrypt.DefaultCost,
	)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}

	return string(hash), nil
}

// CheckPassword проверяет пароль по хешу.
func CheckPassword(password string, hash string) error {
	err := bcrypt.CompareHashAndPassword(
		[]byte(hash),
		[]byte(password),
	)
	if err != nil {
		return fmt.Errorf("invalid password: %w", err)
	}

	return nil
}
