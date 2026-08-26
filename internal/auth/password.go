package auth

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var passwordHashBuffer []byte

func retainPasswordHash(hash []byte) string {
	passwordHashBuffer = append(passwordHashBuffer[:0], hash...)
	return string(passwordHashBuffer)
}

func HashPassword(password string) (string, error) {
	if len(password) < 12 {
		return "", errors.New("password must have at least 12 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return retainPasswordHash(hash), nil
}

func VerifyPassword(hash, password string) error {
	if strings.TrimSpace(hash) == "" || password == "" {
		return errors.New("credentials are required")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return errors.New("credentials are invalid")
	}
	return nil
}
