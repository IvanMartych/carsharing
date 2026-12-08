package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"carsharing/internal/apperr"

	"github.com/jackc/pgx/v5"
)

type Result struct {
	Status int
	Body   json.RawMessage
}

// Lock исключает ожидание удаления старого результата уже после выбора времени
// операции. Отсутствующую запись защищает удерживаемая блокировка пользователя.
func Lock(ctx context.Context, tx pgx.Tx, userID int64, operation, key string) error {
	_, err := tx.Exec(ctx, `SELECT id FROM public.idempotency_records
		WHERE user_id=$1 AND operation=$2 AND key=$3 FOR UPDATE`, userID, operation, key)
	return err
}

func ValidKey(key string) bool {
	if len(key) < 16 || len(key) > 128 {
		return false
	}
	for _, c := range key {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// Fingerprint получает уже нормализованную типизированную команду.
func Fingerprint(command any) ([]byte, error) {
	body, err := json.Marshal(command)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(body)
	return hash[:], nil
}

// Replay вызывается после блокировки пользователя: параллельные команды одного
// пользователя не смогут одновременно решить, что успешного результата ещё нет.
func Replay(ctx context.Context, tx pgx.Tx, userID int64, operation, key string, hash []byte, moment time.Time) (Result, bool, error) {
	var result Result
	var storedHash []byte
	err := tx.QueryRow(ctx, `
		SELECT request_hash,response_status,response_body
		FROM public.idempotency_records
		WHERE user_id=$1 AND operation=$2 AND key=$3 AND expires_at>$4
	`, userID, operation, key, moment).Scan(&storedHash, &result.Status, &result.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, false, nil
	}
	if err != nil {
		return Result{}, false, err
	}
	if !bytes.Equal(storedHash, hash) {
		return Result{}, false, &apperr.Error{Kind: apperr.Conflict, Code: "IDEMPOTENCY_KEY_REUSED", Message: "Ключ уже использован для другой команды"}
	}
	return result, true, nil
}

func Save(ctx context.Context, tx pgx.Tx, userID int64, operation, key string, hash []byte, moment time.Time, ttl time.Duration, status int, payload any) (Result, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return Result{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.idempotency_records
		WHERE user_id=$1 AND operation=$2 AND key=$3 AND expires_at<=$4`, userID, operation, key, moment); err != nil {
		return Result{}, err
	}
	result := Result{Status: status}
	// Первый ответ тоже читается из jsonb: его форма совпадает с последующим повтором.
	err = tx.QueryRow(ctx, `
		WITH moment AS (SELECT clock_timestamp() AS created)
		INSERT INTO public.idempotency_records
			(user_id,operation,key,request_hash,response_status,response_body,created_at,expires_at)
		SELECT $1,$2,$3,$4,$5,$6,created,created+$7::bigint*interval '1 second' FROM moment
		RETURNING response_body
	`, userID, operation, key, hash, status, body, int64(ttl/time.Second)).Scan(&result.Body)
	return result, err
}
