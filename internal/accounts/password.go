package accounts

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const passwordParameters = "$argon2id$v=19$m=19456,t=2,p=1$"

type PasswordHasher struct {
	slots chan struct{}
}

func NewPasswordHasher() *PasswordHasher {
	return &PasswordHasher{slots: make(chan struct{}, 4)}
}

func validPassword(password string) bool {
	length := utf8.RuneCountInString(password)
	return utf8.ValidString(password) && length >= 12 && length <= 128
}

func (h *PasswordHasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", errors.New("generate password salt")
	}
	key, err := h.derive(ctx, password, salt)
	if err != nil {
		return "", err
	}
	return passwordParameters + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key), nil
}

func (h *PasswordHasher) Verify(ctx context.Context, encoded, password string) (bool, error) {
	if !strings.HasPrefix(encoded, passwordParameters) {
		return false, errors.New("unsupported password hash format")
	}
	parts := strings.Split(strings.TrimPrefix(encoded, passwordParameters), "$")
	if len(parts) != 2 {
		return false, errors.New("invalid password hash format")
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[0])
	expected, keyErr := base64.RawStdEncoding.DecodeString(parts[1])
	if saltErr != nil || keyErr != nil || len(salt) != 16 || len(expected) != 32 {
		return false, errors.New("invalid password hash parameters")
	}
	key, err := h.derive(ctx, password, salt)
	return err == nil && subtle.ConstantTimeCompare(key, expected) == 1, err
}

func (h *PasswordHasher) derive(ctx context.Context, password string, salt []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	// Параметры не берутся из недоверенного хеша; четыре вычисления ограничивают расход памяти.
	key := argon2.IDKey([]byte(password), salt, 2, 19456, 1, 32)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return key, nil
}
