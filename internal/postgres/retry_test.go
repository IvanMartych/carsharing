package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRetryOnlyConfirmedTransactionConflicts(t *testing.T) {
	for _, code := range []string{"40001", "40P01", "23505", "23514"} {
		calls := 0
		err := RetryConflict(context.Background(), func() error { calls++; return fmt.Errorf("transaction: %w", &pgconn.PgError{Code: code}) })
		expected := 1
		if code == "40001" || code == "40P01" {
			expected = 3
		}
		if calls != expected || err == nil {
			t.Fatalf("%s: calls=%d, expected %d", code, calls, expected)
		}
	}
	calls := 0
	err := RetryConflict(context.Background(), func() error { calls++; return errors.New("connection lost during commit") })
	if calls != 1 || err == nil {
		t.Fatal("uncertain COMMIT was retried automatically")
	}
}

func TestRetryRespectsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	err := RetryConflict(ctx, func() error { calls++; return &pgconn.PgError{Code: "40P01"} })
	if calls != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("retry ignored cancellation: %d %v", calls, err)
	}
}
