package trips

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/bookings"
	"carsharing/internal/catalog"
	"carsharing/internal/config"
	"carsharing/internal/idempotency"
	"carsharing/internal/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type tripFixture struct {
	ctx                            context.Context
	pool, owner                    *pgxpool.Pool
	trips                          *Service
	bookings                       *bookings.Service
	catalog                        *catalog.Service
	admin, operator, client, other access.Actor
	vin, prefix                    string
	emails                         []string
	category, zone, distantZone    int64
}

func (f *tripFixture) asOwner(ctx context.Context, action func(pgx.Tx) error) error {
	return postgres.WithTransaction(ctx, f.owner, access.Actor{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE carsharing_owner"); err != nil {
			return err
		}
		return action(tx)
	})
}

func newTripFixture(t *testing.T) *tripFixture {
	t.Helper()
	if os.Getenv("RUN_TRIP_TESTS") != "1" {
		t.Skip("set RUN_TRIP_TESTS=1 with migration credentials and a separate *_test database")
	}
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(cfg.Database.Name, "_test") {
		t.Fatal("RUN_TRIP_TESTS requires a separate database whose name ends in _test")
	}
	migrationConfig, err := config.LoadMigrationDatabase()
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
	owner, err := postgres.Open(ctx, migrationConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	var occupied bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.users) OR EXISTS(SELECT 1 FROM public.cars)
		OR EXISTS(SELECT 1 FROM public.finish_zones)`).Scan(&occupied); err != nil {
		t.Fatal(err)
	}
	if occupied {
		t.Fatal("RUN_TRIP_TESTS requires an empty migrated test database; do not load demonstration data")
	}
	f := &tripFixture{ctx: ctx, pool: pool, owner: owner}
	secret := make([]byte, 7)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	f.prefix = "trip-" + hex.EncodeToString(secret)
	f.vin = "CCC" + strings.ToUpper(hex.EncodeToString(secret))
	for i := 0; i < 4; i++ {
		f.emails = append(f.emails, fmt.Sprintf("%s-%d@example.test", f.prefix, i))
	}
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		if err := f.cleanup(cleanupCtx); err != nil {
			t.Errorf("clean trip fixtures: %v", err)
		}
	})
	err = f.asOwner(ctx, func(tx pgx.Tx) error {
		actors := []*access.Actor{&f.admin, &f.operator, &f.client, &f.other}
		roles := []access.Role{access.Admin, access.Operator, access.Client, access.Client}
		for i, actor := range actors {
			var license *string
			if roles[i] == access.Client {
				value := fmt.Sprintf("%010d", (time.Now().UnixNano()%1000000000)*10+int64(i))
				license = &value
			}
			if err := tx.QueryRow(ctx, `INSERT INTO public.users (email,password_hash,first_name,last_name,role,driver_license_number)
				VALUES ($1,'fixture','Test','Trip',$2,$3) RETURNING id`, f.emails[i], roles[i], license).Scan(&actor.UserID); err != nil {
				return err
			}
			actor.Role, actor.RequestID = roles[i], f.prefix
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f.catalog, err = catalog.NewService(pool, catalog.Options{RefuelDelay: 12 * time.Hour, IdempotencyTTL: 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	f.bookings, err = bookings.NewService(pool, bookings.Options{TTL: 15 * time.Minute, MinimumFuelL: "5.000", IdempotencyTTL: 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	f.trips, err = NewService(pool, Options{MinimumFuelL: "5.000", IdempotencyTTL: 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	model, err := f.catalog.CreateModel(ctx, f.operator, catalog.ModelInput{Brand: f.prefix, ModelName: "Sedan", ModelYear: 2025, Transmission: "automatic", Seats: 5, TankCapacityL: "50", ConsumptionLPer100km: "8"})
	if err != nil {
		t.Fatal(err)
	}
	active := true
	category, err := f.catalog.CreateCategory(ctx, f.admin, catalog.CategoryInput{Name: f.prefix, IsActive: &active})
	if err != nil {
		t.Fatal(err)
	}
	f.category = category.ID
	if _, err := f.catalog.CreatePrice(ctx, f.admin, catalog.NewPriceInput{TariffCategoryID: f.category, PriceInput: catalog.PriceInput{PricePerMinuteKopecks: 1500}}); err != nil {
		t.Fatal(err)
	}
	lat, lng := 55.75, 37.61
	zoneInput := catalog.ZoneInput{Name: f.prefix, CenterLatitude: &lat, CenterLongitude: &lng, RadiusM: "1000", IsActive: &active}
	zone, err := f.catalog.CreateZone(ctx, f.admin, zoneInput)
	if err != nil {
		t.Fatal(err)
	}
	f.zone = zone.ID
	zoneInput.Name = f.prefix + "-overlap"
	if _, err := f.catalog.CreateZone(ctx, f.admin, zoneInput); err != nil {
		t.Fatal(err)
	}
	far := 56.75
	zoneInput.Name = f.prefix + "-far"
	zoneInput.CenterLatitude = &far
	distantZone, err := f.catalog.CreateZone(ctx, f.admin, zoneInput)
	if err != nil {
		t.Fatal(err)
	}
	f.distantZone = distantZone.ID
	if _, err := f.catalog.CreateCar(ctx, f.operator, catalog.NewCarInput{VIN: f.vin, ModelID: model.ID, CarInput: catalog.CarInput{
		RegistrationNumber: strings.ToUpper(hex.EncodeToString(secret)), TariffCategoryID: f.category, Status: "in_service", FuelL: "5", Latitude: &lat, Longitude: &lng,
	}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cancel)
	return f
}

func (f *tripFixture) cleanup(ctx context.Context) error {
	return f.asOwner(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('carsharing.actor_user_id',COALESCE((SELECT id::text FROM public.users WHERE email=$1),''),true)`, f.emails[0]); err != nil {
			return err
		}
		for _, table := range []string{"payments", "trips", "bookings"} {
			if _, err := tx.Exec(ctx, "ALTER TABLE public."+table+" DISABLE TRIGGER "+table+"_guard"); err != nil {
				return err
			}
		}
		for _, statement := range []struct {
			sql  string
			args []any
		}{
			{`DELETE FROM public.audit_log WHERE (entity_type='bookings' AND entity_key IN (SELECT id::text FROM public.bookings WHERE car_vin=$1))
				OR (entity_type='trips' AND entity_key IN (SELECT t.id::text FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id WHERE b.car_vin=$1))`, []any{f.vin}},
			{"DELETE FROM public.payments WHERE trip_id IN (SELECT t.id FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id WHERE b.car_vin=$1)", []any{f.vin}},
			{"DELETE FROM public.trips WHERE booking_id IN (SELECT id FROM public.bookings WHERE car_vin=$1)", []any{f.vin}},
			{"DELETE FROM public.bookings WHERE car_vin=$1", []any{f.vin}},
			{"DELETE FROM public.cars WHERE vin=$1", []any{f.vin}},
			{"DELETE FROM public.tariff_prices WHERE tariff_category_id=$1", []any{f.category}},
			{"DELETE FROM public.tariff_categories WHERE id=$1", []any{f.category}},
			{"DELETE FROM public.finish_zones WHERE name=ANY($1::text[])", []any{[]string{f.prefix, f.prefix + "-overlap", f.prefix + "-far"}}},
			{"DELETE FROM public.car_models WHERE brand=$1", []any{f.prefix}},
			{"DELETE FROM public.audit_log WHERE actor_user_id IN (SELECT id FROM public.users WHERE email=ANY($1::text[])) OR (entity_type='cars' AND entity_key=$2)", []any{f.emails, f.vin}},
			{"DELETE FROM public.users WHERE email=ANY($1::text[])", []any{f.emails}},
		} {
			if _, err := tx.Exec(ctx, statement.sql, statement.args...); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
			return err
		}
		for _, table := range []string{"payments", "trips", "bookings"} {
			if _, err := tx.Exec(ctx, "ALTER TABLE public."+table+" ENABLE TRIGGER "+table+"_guard"); err != nil {
				return err
			}
		}
		return nil
	})
}

func decodeTrip(t *testing.T, result idempotency.Result) Trip {
	t.Helper()
	var trip Trip
	if err := json.Unmarshal(result.Body, &trip); err != nil {
		t.Fatal(err)
	}
	return trip
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	problem := apperr.Classify(err)
	if problem == nil || problem.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

func (f *tripFixture) bookAndStart(t *testing.T) (bookings.Booking, Trip) {
	t.Helper()
	result, err := f.bookings.Create(f.ctx, f.client, "trip-fixture-book-0001", bookings.CreateInput{CarVIN: f.vin})
	if err != nil {
		t.Fatal(err)
	}
	var booking bookings.Booking
	if err := json.Unmarshal(result.Body, &booking); err != nil {
		t.Fatal(err)
	}
	start := booking.CreatedAt.Add(time.Second)
	controlled := *f.trips
	controlled.now = func(context.Context, pgx.Tx) (time.Time, error) { return start, nil }
	result, err = controlled.Start(f.ctx, f.client, "trip-fixture-start-0001", booking.ID)
	if err != nil {
		t.Fatal(err)
	}
	return booking, decodeTrip(t, result)
}

func TestTripLifecycleIntegration(t *testing.T) {
	f := newTripFixture(t)
	booking, trip := f.bookAndStart(t)
	if trip.Payment != nil || trip.StartFuelL != "5.000" || trip.PricePerMinuteKopecks != 1500 {
		t.Fatal("incorrect start snapshot")
	}
	_, err := f.trips.Get(f.ctx, f.other, trip.ID)
	if problem := apperr.Classify(err); problem == nil || problem.Kind != apperr.NotFound {
		t.Fatal("another client read the trip")
	}
	_, err = f.trips.Start(f.ctx, f.other, "wrong-owner-start-0001", booking.ID)
	if problem := apperr.Classify(err); problem == nil || problem.Kind != apperr.NotFound {
		t.Fatal("another client started the booking")
	}
	repeated, err := f.trips.Start(f.ctx, f.client, "trip-fixture-start-0002", booking.ID)
	if err != nil || repeated.Status != 200 || decodeTrip(t, repeated).ID != trip.ID {
		t.Fatal("repeated start created a different trip")
	}
	_, err = f.bookings.Cancel(f.ctx, f.client, "cancel-used-booking-001", booking.ID)
	requireCode(t, err, "BOOKING_ALREADY_USED")
	_, err = f.catalog.Refuel(f.ctx, f.operator, "busy-refuel-key-0001", f.vin, catalog.RefuelInput{FuelL: "40"})
	requireCode(t, err, "CAR_BUSY")
	inactive := false
	if _, err := f.catalog.UpdateCategory(f.ctx, f.admin, f.category, catalog.CategoryInput{Name: f.prefix, IsActive: &inactive}); err != nil {
		t.Fatal(err)
	}
	end := trip.StartedAt.Add(60*time.Second + time.Microsecond)
	controlled := *f.trips
	controlled.now = func(context.Context, pgx.Tx) (time.Time, error) { return end, nil }
	lat, lng := 55.9, 37.61
	_, err = controlled.Finish(f.ctx, f.client, "finish-correctable-001", trip.ID, FinishInput{Latitude: &lat, Longitude: &lng})
	requireCode(t, err, "OUTSIDE_FINISH_ZONE")
	lat = 56.75
	_, err = controlled.Finish(f.ctx, f.client, "finish-not-enough-0001", trip.ID, FinishInput{Latitude: &lat, Longitude: &lng})
	requireCode(t, err, "INSUFFICIENT_FUEL")
	lat, lng = 55.751, 37.612
	finished, err := controlled.Finish(f.ctx, f.client, "finish-correctable-001", trip.ID, FinishInput{Latitude: &lat, Longitude: &lng})
	if err != nil {
		t.Fatal(err)
	}
	final := decodeTrip(t, finished)
	if final.TotalPriceKopecks == nil || *final.TotalPriceKopecks != 3000 || final.BillableMinutes == nil || *final.BillableMinutes != 2 ||
		final.Payment == nil || final.Payment.AmountKopecks != 3000 || final.FinishZoneID == nil || *final.FinishZoneID != f.zone {
		t.Fatalf("incorrect completed result: %+v", final)
	}
	replay, err := controlled.Finish(f.ctx, f.client, "finish-correctable-001", trip.ID, FinishInput{Latitude: &lat, Longitude: &lng})
	if err != nil || !bytes.Equal(replay.Body, finished.Body) {
		t.Fatal("repeated completion changed its saved result")
	}
	centerLat, centerLng := 55.75, 37.61
	if _, err := f.catalog.UpdateZone(f.ctx, f.admin, f.zone, catalog.ZoneInput{Name: f.prefix, CenterLatitude: &centerLat, CenterLongitude: &centerLng, RadiusM: "1000", IsActive: &inactive}); err != nil {
		t.Fatal(err)
	}
	replay, err = controlled.Finish(f.ctx, f.client, "finish-again-new-key-01", trip.ID, FinishInput{Latitude: &lat, Longitude: &lng})
	if err != nil || !bytes.Equal(replay.Body, finished.Body) {
		t.Fatal("historical repeat depended on the current zone")
	}
	lat = 55.752
	_, err = controlled.Finish(f.ctx, f.client, "finish-different-point", trip.ID, FinishInput{Latitude: &lat, Longitude: &lng})
	requireCode(t, err, "TRIP_ALREADY_FINISHED")
	var belowThreshold bool
	if err := f.pool.QueryRow(f.ctx, "SELECT fuel_l<5 FROM public.cars WHERE vin=$1", f.vin).Scan(&belowThreshold); err != nil || !belowThreshold {
		t.Fatal("finishing below booking threshold failed")
	}
	current, err := f.trips.Current(f.ctx, f.client)
	if err != nil || current.Trip != nil {
		t.Fatal("completed trip remained current")
	}
	refueled, err := f.catalog.Refuel(f.ctx, f.operator, "refuel-after-trip-001", f.vin, catalog.RefuelInput{FuelL: "40"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.catalog.Refuel(f.ctx, f.operator, "refuel-after-trip-001", f.vin, catalog.RefuelInput{FuelL: "040.000"})
	if err != nil || !bytes.Equal(refueled.Body, again.Body) {
		t.Fatal("refuel repeat extended its unavailability")
	}
}

func TestPaymentFailureRollsBackIntegration(t *testing.T) {
	f := newTripFixture(t)
	booking, trip := f.bookAndStart(t)
	constraint := pgx.Identifier{"trip_test_payment_" + strings.TrimPrefix(f.prefix, "trip-")}.Sanitize()
	add := fmt.Sprintf("ALTER TABLE public.payments ADD CONSTRAINT %s CHECK (trip_id <> %d) NOT VALID", constraint, trip.ID)
	if err := f.asOwner(f.ctx, func(tx pgx.Tx) error { _, err := tx.Exec(f.ctx, add); return err }); err != nil {
		t.Fatal(err)
	}
	drop := func(ctx context.Context) error {
		return f.asOwner(ctx, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "ALTER TABLE public.payments DROP CONSTRAINT IF EXISTS "+constraint)
			return err
		})
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := drop(ctx); err != nil {
			t.Error(err)
		}
	})
	var before int64
	if err := f.pool.QueryRow(f.ctx, "SELECT count(*) FROM public.audit_log WHERE actor_user_id=$1", f.client.UserID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	lat, lng := 55.75, 37.61
	controlled := *f.trips
	end := trip.StartedAt.Add(time.Second)
	controlled.now = func(context.Context, pgx.Tx) (time.Time, error) { return end, nil }
	if _, err := controlled.Finish(f.ctx, f.client, "payment-failure-retry1", trip.ID, FinishInput{Latitude: &lat, Longitude: &lng}); err == nil {
		t.Fatal("injected payment error was ignored")
	}
	actual, err := f.trips.Get(f.ctx, f.client, trip.ID)
	if err != nil || actual.EndedAt != nil || actual.Payment != nil {
		t.Fatal("payment failure left a partial trip")
	}
	car, err := f.catalog.GetCar(f.ctx, f.operator, f.vin)
	if err != nil || car.FuelL != "5.000" || car.Latitude != 55.75 {
		t.Fatal("payment failure changed the car")
	}
	var after int64
	if err := f.pool.QueryRow(f.ctx, "SELECT count(*) FROM public.audit_log WHERE actor_user_id=$1", f.client.UserID).Scan(&after); err != nil || after != before {
		t.Fatal("failed completion retained its audit")
	}
	if err := drop(f.ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := controlled.Finish(f.ctx, f.client, "payment-failure-retry1", trip.ID, FinishInput{Latitude: &lat, Longitude: &lng}); err != nil {
		t.Fatal("failed completion consumed its key", booking.ID, err)
	}
}

func TestConcurrentFinishIntegration(t *testing.T) {
	f := newTripFixture(t)
	booking, trip := f.bookAndStart(t)
	held := make(chan uint32, 1)
	release := make(chan struct{})
	gated := *f.trips
	gated.now = func(ctx context.Context, tx pgx.Tx) (time.Time, error) {
		select {
		case held <- tx.Conn().PgConn().PID():
		case <-ctx.Done():
			return time.Time{}, ctx.Err()
		}
		select {
		case <-release:
			return trip.StartedAt.Add(time.Second), nil
		case <-ctx.Done():
			return time.Time{}, ctx.Err()
		}
	}
	type outcome struct {
		result idempotency.Result
		err    error
	}
	first, second := make(chan outcome, 1), make(chan outcome, 1)
	lat, lng := 55.75, 37.61
	go func() {
		result, err := gated.Finish(f.ctx, f.client, "concurrent-finish-001", trip.ID, FinishInput{Latitude: &lat, Longitude: &lng})
		first <- outcome{result, err}
	}()
	var blocker uint32
	select {
	case blocker = <-held:
	case <-f.ctx.Done():
		t.Fatal(f.ctx.Err())
	}
	go func() {
		result, err := f.trips.Finish(f.ctx, f.client, "concurrent-finish-002", trip.ID, FinishInput{Latitude: &lat, Longitude: &lng})
		second <- outcome{result, err}
	}()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiting bool
		if err := f.pool.QueryRow(f.ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1::integer=ANY(pg_blocking_pids(pid)))`, int64(blocker)).Scan(&waiting); err != nil {
			close(release)
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case <-ticker.C:
		case <-f.ctx.Done():
			close(release)
			t.Fatal(f.ctx.Err())
		}
	}
	close(release)
	a, b := <-first, <-second
	if a.err != nil || b.err != nil || !bytes.Equal(a.result.Body, b.result.Body) {
		t.Fatal("concurrent completion changed the result", booking.ID, a.err, b.err)
	}
	var count int64
	if err := f.pool.QueryRow(f.ctx, "SELECT count(*) FROM public.payments WHERE trip_id=$1", trip.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("concurrent completion produced more than one payment")
	}
}

func TestStartAtExpirationBoundaryIntegration(t *testing.T) {
	f := newTripFixture(t)
	result, err := f.bookings.Create(f.ctx, f.client, "expiring-trip-book-001", bookings.CreateInput{CarVIN: f.vin})
	if err != nil {
		t.Fatal(err)
	}
	var booking bookings.Booking
	if err := json.Unmarshal(result.Body, &booking); err != nil {
		t.Fatal(err)
	}
	controlled := *f.trips
	controlled.now = func(context.Context, pgx.Tx) (time.Time, error) { return booking.ExpiresAt, nil }
	_, err = controlled.Start(f.ctx, f.client, "expired-trip-start-001", booking.ID)
	requireCode(t, err, "BOOKING_EXPIRED")
	var expired bool
	if err := f.pool.QueryRow(f.ctx, "SELECT status='expired' AND closed_at=expires_at FROM public.bookings WHERE id=$1", booking.ID).Scan(&expired); err != nil || !expired {
		t.Fatal("expired start rolled back its expiry transition")
	}
	var count int64
	if err := f.pool.QueryRow(f.ctx, "SELECT count(*) FROM public.trips WHERE booking_id=$1", booking.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("trip was created at the expiration boundary")
	}
}
