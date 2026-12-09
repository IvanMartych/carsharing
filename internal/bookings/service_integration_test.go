package bookings

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/config"
	"carsharing/internal/idempotency"
	"carsharing/internal/paging"
	"carsharing/internal/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type bookingFixture struct {
	ctx      context.Context
	pool     *pgxpool.Pool
	service  *Service
	clients  [2]access.Actor
	vins     [2]string
	category int64
	created  time.Time
}

func newBookingFixture(t *testing.T) *bookingFixture {
	t.Helper()
	if os.Getenv("RUN_BOOKING_TESTS") != "1" {
		t.Skip("set RUN_BOOKING_TESTS=1 and use a separate *_test database for committed/concurrent scenarios")
	}
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cfg.Database.Name, "_test") {
		t.Fatal("RUN_BOOKING_TESTS requires a separate database whose name ends in _test")
	}
	migrationCfg, err := config.LoadMigrationDatabase()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	cfg.Database.MaxConnections = 10
	pool, err := postgres.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	owner, err := postgres.Open(ctx, migrationCfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	service, err := NewService(pool, Options{TTL: 15 * time.Minute, MinimumFuelL: "5.000", IdempotencyTTL: 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	fixture := &bookingFixture{ctx: ctx, pool: pool, service: service}
	secret := make([]byte, 7)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	prefix := "booking-" + hex.EncodeToString(secret)
	fixture.vins = [2]string{"AAA" + strings.ToUpper(hex.EncodeToString(secret)), "BBB" + strings.ToUpper(hex.EncodeToString(secret))}

	// Исторические строки удаляются только в явно выделенной тестовой БД.
	// DDL и удаление своих записей входят в одну транзакцию: триггеры всегда
	// восстанавливаются, в том числе при ошибке. Чужие строки не удаляются.
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		err := postgres.WithTransaction(cleanupCtx, owner, access.Actor{}, func(tx pgx.Tx) error {
			if _, err := tx.Exec(cleanupCtx, "SET LOCAL ROLE carsharing_owner"); err != nil {
				return err
			}
			if _, err := tx.Exec(cleanupCtx, `SELECT set_config('carsharing.actor_user_id',COALESCE((SELECT id::text FROM public.users WHERE email=$1),''),true)`, prefix+"-0@example.test"); err != nil {
				return err
			}
			if _, err := tx.Exec(cleanupCtx, `ALTER TABLE public.bookings DISABLE TRIGGER bookings_guard`); err != nil {
				return err
			}
			for _, statement := range []struct {
				sql  string
				args []any
			}{
				{"DELETE FROM public.audit_log WHERE entity_type='bookings' AND entity_key IN (SELECT id::text FROM public.bookings WHERE user_id IN (SELECT id FROM public.users WHERE email=ANY($1::text[])))", []any{[]string{prefix + "-0@example.test", prefix + "-1@example.test"}}},
				{"DELETE FROM public.bookings WHERE user_id IN (SELECT id FROM public.users WHERE email=ANY($1::text[]))", []any{[]string{prefix + "-0@example.test", prefix + "-1@example.test"}}},
				{"DELETE FROM public.cars WHERE vin=ANY($1::text[])", []any{fixture.vins[:]}},
				{"DELETE FROM public.audit_log WHERE entity_type='tariff_prices' AND entity_key IN (SELECT id::text FROM public.tariff_prices WHERE tariff_category_id=$1)", []any{fixture.category}},
				{"DELETE FROM public.tariff_prices WHERE tariff_category_id=$1", []any{fixture.category}},
				{"DELETE FROM public.tariff_categories WHERE id=$1", []any{fixture.category}},
				{"DELETE FROM public.car_models WHERE brand=$1", []any{prefix}},
				{"DELETE FROM public.audit_log WHERE actor_user_id IN (SELECT id FROM public.users WHERE email=ANY($1::text[])) OR (entity_type='cars' AND entity_key=ANY($2::text[]))", []any{[]string{prefix + "-0@example.test", prefix + "-1@example.test"}, fixture.vins[:]}},
				{"DELETE FROM public.users WHERE email=ANY($1::text[])", []any{[]string{prefix + "-0@example.test", prefix + "-1@example.test"}}},
			} {
				if _, err := tx.Exec(cleanupCtx, statement.sql, statement.args...); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(cleanupCtx, "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
				return err
			}
			_, err := tx.Exec(cleanupCtx, "ALTER TABLE public.bookings ENABLE TRIGGER bookings_guard")
			return err
		})
		if err != nil {
			t.Errorf("clean booking test fixtures: %v", err)
		}
	})
	err = postgres.WithTransaction(ctx, owner, access.Actor{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE carsharing_owner"); err != nil {
			return err
		}
		for i := range fixture.clients {
			var id int64
			license := fmt.Sprintf("%010d", (time.Now().UnixNano()%100000000)*10+int64(i))
			if err := tx.QueryRow(ctx, `INSERT INTO public.users (email,password_hash,first_name,last_name,role,driver_license_number)
				VALUES ($1,'fixture','Test','Client','client',$2) RETURNING id`, fmt.Sprintf("%s-%d@example.test", prefix, i), license).Scan(&id); err != nil {
				return err
			}
			fixture.clients[i] = access.Actor{UserID: id, Role: access.Client, RequestID: prefix}
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('carsharing.actor_user_id',$1,true),set_config('carsharing.request_id',$2,true)`, fmt.Sprint(fixture.clients[0].UserID), prefix); err != nil {
			return err
		}
		var model int64
		if err := tx.QueryRow(ctx, `INSERT INTO public.car_models (brand,model_name,model_year,transmission,seats,tank_capacity_l,consumption_l_per_100km)
			VALUES ($1,'Sedan',2025,'automatic',5,50,8) RETURNING id`, prefix).Scan(&model); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "INSERT INTO public.tariff_categories (name) VALUES ($1) RETURNING id", prefix).Scan(&fixture.category); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO public.tariff_prices (tariff_category_id,price_per_minute_kopecks,valid_from)
			VALUES ($1,1500,clock_timestamp()-interval '1 day')`, fixture.category); err != nil {
			return err
		}
		for i, vin := range fixture.vins {
			if _, err := tx.Exec(ctx, `INSERT INTO public.cars (vin,registration_number,model_id,tariff_category_id,fuel_l,latitude,longitude)
				VALUES ($1,$2,$3,$4,5,55.75,$5::text::numeric)`, vin, strings.ToUpper(hex.EncodeToString(secret)+fmt.Sprint(i)), model, fixture.category, []string{"37.610000", "37.611000"}[i]); err != nil {
				return err
			}
		}
		return tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&fixture.created)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cancel)
	return fixture
}

func decodeBooking(t *testing.T, result idempotency.Result) Booking {
	t.Helper()
	var booking Booking
	if err := json.Unmarshal(result.Body, &booking); err != nil {
		t.Fatal(err)
	}
	return booking
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	problem := apperr.Classify(err)
	if problem == nil || problem.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

func TestBookingLifecycleIntegration(t *testing.T) {
	f := newBookingFixture(t)
	lat, lng := 55.75, 37.61
	search, err := f.service.Search(f.ctx, f.clients[0], SearchFilter{Query: paging.Query{Limit: 20}, Latitude: &lat, Longitude: &lng, CategoryID: f.category})
	if err != nil || len(search.Items) != 2 || search.Items[0].VIN != f.vins[0] || search.Items[0].DistanceM != "0.000" {
		t.Fatalf("search or numeric ordering failed: %+v %v", search, err)
	}
	key := "create-booking-0001"
	result, err := f.service.Create(f.ctx, f.clients[0], key, CreateInput{CarVIN: strings.ToLower(f.vins[0])})
	if err != nil {
		t.Fatal(err)
	}
	booking := decodeBooking(t, result)
	if booking.ExpiresAt.Sub(booking.CreatedAt) != 15*time.Minute {
		t.Fatal("wrong booking duration")
	}
	replayed, err := f.service.Create(f.ctx, f.clients[0], key, CreateInput{CarVIN: f.vins[0]})
	if err != nil || result.Status != replayed.Status || !bytes.Equal(result.Body, replayed.Body) {
		t.Fatal("replay changed the response or extended the booking")
	}
	_, err = f.service.Create(f.ctx, f.clients[0], key, CreateInput{CarVIN: f.vins[1]})
	requireCode(t, err, "IDEMPOTENCY_KEY_REUSED")
	_, err = f.service.Create(f.ctx, f.clients[1], "create-booking-0002", CreateInput{CarVIN: f.vins[0]})
	requireCode(t, err, "CAR_BUSY")
	_, err = f.service.Create(f.ctx, f.clients[0], "create-booking-0003", CreateInput{CarVIN: f.vins[1]})
	requireCode(t, err, "CLIENT_HAS_ACTIVE_RENTAL")
	_, err = f.service.Get(f.ctx, f.clients[1], booking.ID)
	if problem := apperr.Classify(err); problem == nil || problem.Kind != apperr.NotFound {
		t.Fatalf("another client read a booking: %v", err)
	}
	cancelled, err := f.service.Cancel(f.ctx, f.clients[0], "cancel-booking-0001", booking.ID)
	if err != nil || decodeBooking(t, cancelled).Status != "cancelled" {
		t.Fatalf("cancel failed: %v", err)
	}
	again, err := f.service.Cancel(f.ctx, f.clients[0], "cancel-booking-0002", booking.ID)
	if err != nil || !bytes.Equal(cancelled.Body, again.Body) {
		t.Fatal("repeat cancellation changed the event")
	}
	if _, err := f.service.Create(f.ctx, f.clients[1], "create-booking-0002", CreateInput{CarVIN: f.vins[0]}); err != nil {
		t.Fatal("failed command consumed its idempotency key", err)
	}
}

func TestExpirationBoundaryIntegration(t *testing.T) {
	f := newBookingFixture(t)
	past := f.created.Add(-20 * time.Minute)
	oldService := *f.service
	oldService.now = func(context.Context, pgx.Tx) (time.Time, error) { return past, nil }
	result, err := oldService.Create(f.ctx, f.clients[0], "past-booking-00001", CreateInput{CarVIN: f.vins[0]})
	if err != nil {
		t.Fatal(err)
	}
	booking := decodeBooking(t, result)
	current, err := f.service.Current(f.ctx, f.clients[0])
	if err != nil || current.Booking != nil {
		t.Fatal("expired booking was shown as current")
	}
	view, err := f.service.Get(f.ctx, f.clients[0], booking.ID)
	if err != nil || view.Status != "expired" || view.ClosedAt == nil || !view.ClosedAt.Equal(view.ExpiresAt) {
		t.Fatal("GET did not reflect the actual deadline")
	}
	boundary := *f.service
	boundary.now = func(context.Context, pgx.Tx) (time.Time, error) { return booking.ExpiresAt, nil }
	_, err = boundary.Cancel(f.ctx, f.clients[0], "expired-cancel-0001", booking.ID)
	requireCode(t, err, "BOOKING_EXPIRED")
	var status string
	if err := f.pool.QueryRow(f.ctx, "SELECT status FROM public.bookings WHERE id=$1", booking.ID).Scan(&status); err != nil || status != "expired" {
		t.Fatal("expiry transition rolled back with the public error")
	}
	// Вторая просроченная бронь освобождается самой новой командой, без запуска фоновой задачи.
	if _, err := oldService.Create(f.ctx, f.clients[1], "past-booking-00002", CreateInput{CarVIN: f.vins[1]}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Create(f.ctx, f.clients[0], "new-booking-000001", CreateInput{CarVIN: f.vins[1]}); err != nil {
		t.Fatal("stale status blocked a new booking", err)
	}
}

type commandOutcome struct {
	result idempotency.Result
	err    error
}

func TestCleanupSkipsLockedBookingIntegration(t *testing.T) {
	f := newBookingFixture(t)
	past := f.created.Add(-20 * time.Minute)
	old := *f.service
	old.now = func(context.Context, pgx.Tx) (time.Time, error) { return past, nil }
	result, err := old.Create(f.ctx, f.clients[0], "cleanup-booking-0001", CreateInput{CarVIN: f.vins[0]})
	if err != nil {
		t.Fatal(err)
	}
	booking := decodeBooking(t, result)
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tx.Rollback(context.Background()); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			t.Error(err)
		}
	}()
	var id int64
	if err := tx.QueryRow(f.ctx, "SELECT id FROM public.bookings WHERE id=$1 FOR UPDATE", booking.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Cleanup(f.ctx, 100); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := tx.QueryRow(f.ctx, "SELECT status FROM public.bookings WHERE id=$1", id).Scan(&status); err != nil || status != "active" {
		t.Fatal("worker did not skip a locked booking")
	}
	if err := tx.Rollback(f.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Cleanup(f.ctx, 100); err != nil {
		t.Fatal(err)
	}
	var audited bool
	if err := f.pool.QueryRow(f.ctx, `SELECT EXISTS(SELECT 1 FROM public.audit_log WHERE entity_type='bookings' AND entity_key=$1
		AND new_data->>'status'='expired' AND actor_user_id IS NULL AND request_id='booking-expiration')`, fmt.Sprint(id)).Scan(&audited); err != nil || !audited {
		t.Fatal("background expiration has no system audit")
	}
}

func TestConcurrentBookingIntegration(t *testing.T) {
	for _, scenario := range []string{"one_car", "one_client", "same_command"} {
		t.Run(scenario, func(t *testing.T) {
			f := newBookingFixture(t)
			held := make(chan uint32, 1)
			release := make(chan struct{})
			gated := *f.service
			gated.now = func(ctx context.Context, tx pgx.Tx) (time.Time, error) {
				held <- tx.Conn().PgConn().PID()
				select {
				case <-release:
					return operationTime(ctx, tx)
				case <-ctx.Done():
					return time.Time{}, ctx.Err()
				}
			}
			first := make(chan commandOutcome, 1)
			go func() {
				result, err := gated.Create(f.ctx, f.clients[0], "concurrent-key-0001", CreateInput{CarVIN: f.vins[0]})
				first <- commandOutcome{result, err}
			}()
			var blocker uint32
			select {
			case blocker = <-held:
			case <-f.ctx.Done():
				t.Fatal(f.ctx.Err())
			}
			secondActor, secondVIN, secondKey := f.clients[1], f.vins[0], "concurrent-key-0002"
			if scenario == "one_client" {
				secondActor, secondVIN = f.clients[0], f.vins[1]
			}
			if scenario == "same_command" {
				secondActor, secondKey = f.clients[0], "concurrent-key-0001"
			}
			second := make(chan commandOutcome, 1)
			go func() {
				result, err := f.service.Create(f.ctx, secondActor, secondKey, CreateInput{CarVIN: secondVIN})
				second <- commandOutcome{result, err}
			}()
			// Подтверждаем ожидание в PostgreSQL, а не полагаемся на sleep/расписание горутин.
			ticker := time.NewTicker(5 * time.Millisecond)
			defer ticker.Stop()
			waiting := false
			for !waiting {
				if err := f.pool.QueryRow(f.ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1::integer=ANY(pg_blocking_pids(pid)))`, int64(blocker)).Scan(&waiting); err != nil {
					close(release)
					t.Fatal(err)
				}
				if !waiting {
					select {
					case <-ticker.C:
					case <-f.ctx.Done():
						close(release)
						t.Fatal(f.ctx.Err())
					}
				}
			}
			close(release)
			a, b := <-first, <-second
			if a.err != nil {
				t.Fatal(a.err)
			}
			switch scenario {
			case "one_car":
				requireCode(t, b.err, "CAR_BUSY")
			case "one_client":
				requireCode(t, b.err, "CLIENT_HAS_ACTIVE_RENTAL")
			case "same_command":
				if b.err != nil || !bytes.Equal(a.result.Body, b.result.Body) {
					t.Fatal("concurrent replay created a different result", b.err)
				}
			}
		})
	}
}
