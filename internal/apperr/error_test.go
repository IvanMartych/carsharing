package apperr

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestDatabaseErrorsAreClassifiedWithoutPrivateDetails(t *testing.T) {
	tests := []struct {
		state, code string
		kind        Kind
	}{
		{"23001", "REFERENCE_CONFLICT", Conflict}, {"23503", "REFERENCE_CONFLICT", Conflict},
		{"23P01", "PRICE_PERIOD_OVERLAP", Conflict}, {"23514", "BUSINESS_RULE_CONFLICT", Conflict},
		{"40P01", "DATABASE_BUSY", Unavailable},
	}
	for _, test := range tests {
		err := fmt.Errorf("store failure: %w", &pgconn.PgError{Code: test.state, Message: "private SQL detail", Detail: "private argument"})
		problem := Classify(err)
		if problem == nil || problem.Kind != test.kind || problem.Code != test.code || strings.Contains(problem.Message, "private") {
			t.Fatalf("unsafe classification of %s: %+v", test.state, problem)
		}
	}
}
