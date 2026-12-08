package apperr

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Kind int

const (
	Invalid Kind = iota + 1
	Unauthenticated
	Forbidden
	NotFound
	Conflict
	Unavailable
)

type Error struct {
	Kind    Kind
	Code    string
	Message string
	Fields  []string
}

func (e *Error) Error() string { return e.Message }

func Validation(fields ...string) *Error {
	return &Error{Kind: Invalid, Code: "INVALID_FIELDS", Message: "Проверьте значения полей", Fields: fields}
}

func Missing() *Error {
	return &Error{Kind: NotFound, Code: "NOT_FOUND", Message: "Объект не найден"}
}

func Denied() *Error {
	return &Error{Kind: Forbidden, Code: "FORBIDDEN", Message: "Недостаточно прав для этой операции"}
}

func NoSession() *Error {
	return &Error{Kind: Unauthenticated, Code: "AUTHENTICATION_REQUIRED", Message: "Необходимо войти в систему"}
}

// Classify не возвращает клиенту текст SQL, его параметры и сообщения драйвера.
func Classify(err error) *Error {
	var public *Error
	if errors.As(err, &public) {
		return public
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Missing()
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return &Error{Kind: Unavailable, Code: "REQUEST_TIMEOUT", Message: "Операция не завершилась вовремя"}
	}
	var database *pgconn.PgError
	if !errors.As(err, &database) {
		return nil
	}
	switch database.Code {
	case "23505":
		code, message := "ALREADY_EXISTS", "Запись с такими данными уже существует"
		switch database.ConstraintName {
		case "users_email_unique":
			code, message = "EMAIL_ALREADY_EXISTS", "Этот email уже используется"
		case "users_driver_license_unique":
			code, message = "LICENSE_ALREADY_EXISTS", "Это удостоверение уже зарегистрировано"
		case "bookings_one_active_per_client_uidx":
			code, message = "CLIENT_HAS_ACTIVE_RENTAL", "У вас уже есть действующая бронь"
		case "bookings_one_active_per_car_uidx":
			code, message = "CAR_BUSY", "Автомобиль уже занят"
		}
		return &Error{Kind: Conflict, Code: code, Message: message}
	case "23503", "23001":
		return &Error{Kind: Conflict, Code: "REFERENCE_CONFLICT", Message: "Связанная запись отсутствует или используется другими данными"}
	case "23P01":
		return &Error{Kind: Conflict, Code: "PRICE_PERIOD_OVERLAP", Message: "Периоды цен не должны пересекаться"}
	case "23514":
		if database.ConstraintName == "rentals_client_busy" {
			return &Error{Kind: Conflict, Code: "CLIENT_HAS_ACTIVE_RENTAL", Message: "У вас уже есть действующая аренда"}
		}
		if database.ConstraintName == "rentals_car_busy" {
			return &Error{Kind: Conflict, Code: "CAR_BUSY", Message: "Автомобиль уже занят"}
		}
		return &Error{Kind: Conflict, Code: "BUSINESS_RULE_CONFLICT", Message: "Изменение нарушает правила целостности или сохранения истории"}
	case "23502", "22003", "22007", "22P02", "22021", "22P05", "22023":
		return Validation()
	case "40001", "40P01", "55P03", "57014", "53300", "57P01", "08006":
		return &Error{Kind: Unavailable, Code: "DATABASE_BUSY", Message: "База данных временно недоступна или занята"}
	}
	return nil
}
