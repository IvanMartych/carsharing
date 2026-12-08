#!/bin/sh
set -eu
test "${DATABASE_NAME:-}" = carsharing_test
go run ./cmd/migrate up
go run ./cmd/migrate up
# Тесты пакетов используют собственные фикстуры и выполняются последовательно.
RUN_DB_TESTS=1 RUN_MIGRATION_TESTS=1 RUN_API_TESTS=1 RUN_BOOKING_TESTS=1 RUN_TRIP_TESTS=1 \
  go test -count=1 -p=1 ./...
go run ./cmd/data --profile control
RUN_REPORT_TESTS=1 go test -count=1 ./internal/reports
