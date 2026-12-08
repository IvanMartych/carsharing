package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/postgres"
	"carsharing/internal/validation"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool       *pgxpool.Pool
	passwords  *PasswordHasher
	sessionTTL time.Duration
	dummyHash  string
}

func NewService(ctx context.Context, pool *pgxpool.Pool, sessionTTL time.Duration) (*Service, error) {
	if pool == nil || sessionTTL < time.Minute || sessionTTL > 7*24*time.Hour || sessionTTL%time.Second != 0 {
		return nil, errors.New("accounts require a pool and a session TTL between one minute and seven days")
	}
	hasher := NewPasswordHasher()
	dummy, err := hasher.Hash(ctx, "dummy-account-for-login-timing")
	if err != nil {
		return nil, err
	}
	return &Service{pool: pool, passwords: hasher, sessionTTL: sessionTTL, dummyHash: dummy}, nil
}

func (s *Service) Register(ctx context.Context, input RegisterInput) (User, error) {
	if err := input.NewUser.normalize(); err != nil {
		return User{}, err
	}
	input.DriverLicenseNumber = strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(input.DriverLicenseNumber))
	if !validation.Digits(input.DriverLicenseNumber, 10) {
		return User{}, apperr.Validation("driver_license_number")
	}
	hash, err := s.passwords.Hash(ctx, input.Password)
	if err != nil {
		return User{}, err
	}
	var user User
	err = postgres.WithTransaction(ctx, s.pool, access.Actor{}, func(tx pgx.Tx) error {
		var err error
		user, err = insertUser(ctx, tx, input.NewUser, hash, access.Client, &input.DriverLicenseNumber)
		return err
	})
	return user, err
}

func invalidCredentials() error {
	return &apperr.Error{Kind: apperr.Unauthenticated, Code: "INVALID_CREDENTIALS", Message: "Неверный email или пароль"}
}

func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	email, valid := validation.Email(email)
	if !valid || len([]rune(password)) == 0 || len([]rune(password)) > 128 {
		return Session{}, apperr.Validation("email", "password")
	}
	id, hash, err := findCredentials(ctx, s.pool, email)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := s.passwords.Verify(ctx, s.dummyHash, password); err != nil {
			return Session{}, err
		}
		return Session{}, invalidCredentials()
	}
	if err != nil {
		return Session{}, err
	}
	valid, err = s.passwords.Verify(ctx, hash, password)
	if err != nil {
		return Session{}, err
	}
	if !valid {
		return Session{}, invalidCredentials()
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return Session{}, errors.New("generate session token")
	}
	digest := sha256.Sum256(secret)
	var session Session
	err = postgres.WithTransaction(ctx, s.pool, access.Actor{}, func(tx pgx.Tx) error {
		// Хеш считается до блокировки. После ожидания повторно проверяются допуск и неизменность пароля.
		user, currentHash, err := lockLoginUser(ctx, tx, id)
		if err != nil {
			return err
		}
		if !user.IsActive || currentHash != hash {
			return invalidCredentials()
		}
		session.ExpiresAt, err = insertSession(ctx, tx, id, digest[:], s.sessionTTL)
		if err != nil {
			return err
		}
		session.User = user
		return nil
	})
	if err != nil {
		return Session{}, err
	}
	session.Token = base64.RawURLEncoding.EncodeToString(secret)
	return session, nil
}

func tokenHash(token string) ([]byte, bool) {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(decoded) != 32 {
		return nil, false
	}
	digest := sha256.Sum256(decoded)
	return digest[:], true
}

func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	hash, valid := tokenHash(token)
	if !valid {
		return User{}, apperr.NoSession()
	}
	user, err := findSessionUser(ctx, s.pool, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, apperr.NoSession()
	}
	if err != nil {
		return User{}, err
	}
	if !user.IsActive {
		return User{}, &apperr.Error{Kind: apperr.Forbidden, Code: "ACCOUNT_BLOCKED", Message: "Учётная запись заблокирована"}
	}
	return user, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	hash, valid := tokenHash(token)
	if !valid {
		return nil
	}
	return deleteSession(ctx, s.pool, hash)
}

func (s *Service) UpdateProfile(ctx context.Context, actor access.Actor, input ProfileInput) (User, error) {
	if err := input.normalize(); err != nil {
		return User{}, err
	}
	var user User
	err := postgres.WithTransaction(ctx, s.pool, actor, func(tx pgx.Tx) error {
		var err error
		user, err = updateProfile(ctx, tx, actor.UserID, input)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Denied()
		}
		return err
	})
	return user, err
}
