package httpapi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/accounts"
	"carsharing/internal/bookings"
	"carsharing/internal/catalog"
	"carsharing/internal/config"
	"carsharing/internal/postgres"
	"carsharing/internal/reports"
	"carsharing/internal/trips"

	"github.com/jackc/pgx/v5"
)

// RUN_API_TESTS требует отдельного логина миграций для создания и удаления
// собственных тестовых записей. Прикладные запросы используют ограниченную роль.
func TestApplicationIntegration(t *testing.T) {
	if os.Getenv("RUN_API_TESTS") != "1" {
		t.Skip("set RUN_API_TESTS=1 to check HTTP scenarios against migrated PostgreSQL")
	}
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	migrationConfig, err := config.LoadMigrationDatabase()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, err := postgres.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	owner, err := postgres.Open(ctx, migrationConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	accountService, err := accounts.NewService(ctx, pool, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	catalogService, err := catalog.NewService(pool, catalog.Options{RefuelDelay: cfg.RefuelDelay, IdempotencyTTL: cfg.Bookings.IdempotencyTTL})
	if err != nil {
		t.Fatal(err)
	}
	bookingService, err := bookings.NewService(pool, bookings.Options{TTL: cfg.Bookings.TTL, MinimumFuelL: cfg.Bookings.MinimumFuelL, IdempotencyTTL: cfg.Bookings.IdempotencyTTL})
	if err != nil {
		t.Fatal(err)
	}
	tripService, err := trips.NewService(pool, trips.Options{MinimumFuelL: cfg.Bookings.MinimumFuelL, IdempotencyTTL: cfg.Bookings.IdempotencyTTL})
	if err != nil {
		t.Fatal(err)
	}
	reportService, err := reports.NewService(pool)
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewApplicationHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), pool, time.Second, ApplicationServices{
		Reports: reportService, Accounts: accountService, Catalog: catalogService, Bookings: bookingService, Trips: tripService, SessionTTL: time.Hour, RequestTimeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	prefix := fmt.Sprintf("stage4-%d", time.Now().UnixNano())
	emails := []string{prefix + "-admin@example.test", prefix + "-operator@example.test", prefix + "-client@example.test", prefix + "-duplicate@example.test"}
	secret := make([]byte, 7)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	vin := "ZZZ" + strings.ToUpper(hex.EncodeToString(secret))
	importVIN := "YYY" + strings.ToUpper(hex.EncodeToString(secret))
	password := "test-password-for-stage-four"
	categoryName, zoneName := prefix+" category", prefix+" zone"

	// Очистка выполняется и при падении проверки; чужие записи не затрагиваются.
	defer func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		err := postgres.WithTransaction(cleanupCtx, owner, access.Actor{}, func(tx pgx.Tx) error {
			if _, err := tx.Exec(cleanupCtx, "SET LOCAL ROLE carsharing_owner"); err != nil {
				return err
			}
			if _, err := tx.Exec(cleanupCtx, `SELECT set_config('carsharing.actor_user_id',
				COALESCE((SELECT id::text FROM public.users WHERE email=$1), ''), true)`, emails[0]); err != nil {
				return err
			}
			for _, statement := range []struct {
				sql  string
				args []any
			}{
				{"DELETE FROM public.cars WHERE vin = ANY($1::text[])", []any{[]string{vin, importVIN}}},
				{"DELETE FROM public.tariff_prices WHERE tariff_category_id IN (SELECT id FROM public.tariff_categories WHERE name = $1)", []any{categoryName}},
				{"DELETE FROM public.tariff_categories WHERE name = $1", []any{categoryName}},
				{"DELETE FROM public.finish_zones WHERE name = $1", []any{zoneName}},
				{"DELETE FROM public.car_models WHERE brand = $1", []any{prefix}},
				{"DELETE FROM public.audit_log WHERE actor_user_id IN (SELECT id FROM public.users WHERE email = ANY($1::text[]))", []any{emails}},
				{"DELETE FROM public.users WHERE email = ANY($1::text[])", []any{emails}},
			} {
				if _, err := tx.Exec(cleanupCtx, statement.sql, statement.args...); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("clean stage-four fixtures: %v", err)
		}
	}()

	hash, err := accounts.NewPasswordHasher().Hash(ctx, password)
	if err != nil {
		t.Fatal(err)
	}
	var adminID int64
	if err := postgres.WithTransaction(ctx, owner, access.Actor{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE carsharing_owner"); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO public.users (email,password_hash,first_name,last_name,role)
			VALUES ($1,$2,'Test','Admin','admin') RETURNING id`, emails[0], hash).Scan(&adminID)
	}); err != nil {
		t.Fatal(err)
	}

	request := func(method, path string, input any, cookie *http.Cookie, status int, output any) *httptest.ResponseRecorder {
		t.Helper()
		var body []byte
		if input != nil {
			var err error
			body, err = json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if input != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s: expected %d, got %d: %s", method, path, status, response.Code, response.Body.String())
		}
		if output != nil {
			if err := json.Unmarshal(response.Body.Bytes(), output); err != nil {
				t.Fatal(err)
			}
		}
		return response
	}
	login := func(email string) *http.Cookie {
		t.Helper()
		response := request("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": password}, nil, 200, nil)
		cookies := response.Result().Cookies()
		if len(cookies) != 1 || !cookies[0].HttpOnly || strings.Contains(response.Body.String(), cookies[0].Value) {
			t.Fatal("login did not issue a private HttpOnly cookie")
		}
		return cookies[0]
	}

	registration := accounts.RegisterInput{NewUser: accounts.NewUser{Email: emails[2], Password: password, FirstName: " Test ", LastName: "Client"}, DriverLicenseNumber: fmt.Sprintf("0%09d", time.Now().UnixNano()%1000000000)}
	var client accounts.User
	request("POST", "/api/v1/auth/register", registration, nil, 201, &client)
	if client.Role != access.Client || client.DriverLicenseNumber == nil || *client.DriverLicenseNumber != registration.DriverLicenseNumber || client.FirstName != "Test" {
		t.Fatal("registration lost normalized names, license or client role")
	}
	request("POST", "/api/v1/auth/register", registration, nil, 409, nil)
	registration.Email = emails[3]
	request("POST", "/api/v1/auth/register", registration, nil, 409, nil)
	request("POST", "/api/v1/auth/login", map[string]string{"email": emails[2], "password": "wrong-password"}, nil, 401, nil)
	clientCookie, adminCookie := login(emails[2]), login(emails[0])
	request("PUT", "/api/v1/me", map[string]string{"first_name": "Test", "last_name": "Client", "role": "admin"}, clientCookie, 400, nil)
	request("PUT", "/api/v1/me", accounts.ProfileInput{FirstName: "Updated", LastName: "Client"}, clientCookie, 200, nil)
	request("GET", "/api/v1/cars", nil, clientCookie, 403, nil)
	request("POST", "/api/v1/tariff-categories", map[string]any{}, clientCookie, 403, nil)
	request("DELETE", fmt.Sprintf("/api/v1/admin/staff/%d", adminID), nil, adminCookie, 409, nil)
	var operator accounts.User
	request("POST", "/api/v1/admin/staff", accounts.StaffInput{NewUser: accounts.NewUser{Email: emails[1], Password: password, FirstName: "Test", LastName: "Operator"}, Role: access.Operator}, adminCookie, 201, &operator)
	operatorCookie := login(emails[1])
	request("GET", "/api/v1/tariff-prices", nil, operatorCookie, 403, nil)
	request("GET", "/api/v1/reports/revenue", nil, operatorCookie, 403, nil)

	var model catalog.Model
	modelInput := catalog.ModelInput{Brand: prefix, ModelName: "Sedan", ModelYear: 2025, Transmission: "automatic", Seats: 5, TankCapacityL: "45.000", ConsumptionLPer100km: "7.125"}
	request("POST", "/api/v1/car-models", modelInput, operatorCookie, 201, &model)
	request("PUT", fmt.Sprintf("/api/v1/car-models/%d", model.ID), modelInput, operatorCookie, 200, nil)
	active := false
	var category catalog.Category
	categoryInput := catalog.CategoryInput{Name: categoryName, IsActive: &active}
	request("POST", "/api/v1/tariff-categories", categoryInput, adminCookie, 201, &category)
	categoryPath := fmt.Sprintf("/api/v1/tariff-categories/%d", category.ID)
	request("GET", categoryPath, nil, clientCookie, 404, nil)
	active = true
	request("PUT", categoryPath, categoryInput, adminCookie, 200, nil)
	request("GET", categoryPath, nil, clientCookie, 200, nil)
	var zone catalog.Zone
	latitude, longitude := 0.0, 37.0
	zoneInput := catalog.ZoneInput{Name: zoneName, CenterLatitude: &latitude, CenterLongitude: &longitude, RadiusM: "1500.001", IsActive: &active}
	request("POST", "/api/v1/finish-zones", zoneInput, adminCookie, 201, &zone)
	request("PUT", fmt.Sprintf("/api/v1/finish-zones/%d", zone.ID), zoneInput, operatorCookie, 403, nil)

	var first, future catalog.Price
	request("POST", "/api/v1/tariff-prices", catalog.NewPriceInput{TariffCategoryID: category.ID, PriceInput: catalog.PriceInput{PricePerMinuteKopecks: 1500}}, adminCookie, 201, &first)
	starts := time.Now().UTC().Add(3 * time.Hour).Truncate(time.Microsecond)
	priceInput := catalog.PriceInput{PricePerMinuteKopecks: 1600, ValidFrom: &starts}
	request("POST", "/api/v1/tariff-prices", catalog.NewPriceInput{TariffCategoryID: category.ID, PriceInput: priceInput}, adminCookie, 201, &future)
	for _, delta := range []time.Duration{4 * time.Hour, 2 * time.Hour} {
		starts = time.Now().UTC().Add(delta).Truncate(time.Microsecond)
		request("PUT", fmt.Sprintf("/api/v1/tariff-prices/%d", future.ID), priceInput, adminCookie, 200, nil)
	}
	request("PUT", fmt.Sprintf("/api/v1/tariff-prices/%d", first.ID), priceInput, adminCookie, 409, nil)
	request("DELETE", fmt.Sprintf("/api/v1/tariff-prices/%d", future.ID), nil, adminCookie, 204, nil)
	request("GET", fmt.Sprintf("/api/v1/tariff-prices/%d", first.ID), nil, adminCookie, 200, &first)
	if first.ValidTo != nil {
		t.Fatal("deleting a scheduled price did not reopen its predecessor")
	}

	carInput := catalog.CarInput{RegistrationNumber: "T" + hex.EncodeToString(secret), TariffCategoryID: category.ID, Status: "in_service", FuelL: "35.125", Latitude: &latitude, Longitude: &longitude}
	var car catalog.Car
	request("POST", "/api/v1/cars", catalog.NewCarInput{VIN: vin, ModelID: model.ID, CarInput: carInput}, operatorCookie, 201, &car)
	if car.FuelL != "35.125" || model.ConsumptionLPer100km != "7.125" {
		t.Fatal("exact decimal values changed during round trip")
	}
	if err := postgres.WithTransaction(ctx, owner, access.Actor{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE carsharing_owner"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE public.cars SET unavailable_until=clock_timestamp()+interval '1 hour' WHERE vin=$1", vin)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var maintenanceCars struct {
		Items []catalog.Car `json:"items"`
	}
	request("GET", "/api/v1/cars?status=maintenance&q="+vin, nil, operatorCookie, 200, &maintenanceCars)
	if len(maintenanceCars.Items) != 1 || maintenanceCars.Items[0].Status != "in_service" {
		t.Fatalf("temporary unavailability was not exposed to the maintenance filter: %+v", maintenanceCars.Items)
	}
	// Ошибка второй строки не должна сохранять первую. Повтор с исправленным
	// файлом проверяет реальный HTTP -> service -> PostgreSQL путь импорта.
	csvHeader := "vin,registration_number,model_id,tariff_category_id,status,fuel_l,latitude,longitude,maintenance_note\n"
	csvRow := fmt.Sprintf("%s,U%s,%d,%d,in_service,20.000,55.750000,37.610000,import test\n", importVIN, hex.EncodeToString(secret), model.ID, category.ID)
	importRequest := func(payload string, status int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/cars/import", strings.NewReader(payload))
		req.Header.Set("Content-Type", "text/csv")
		req.AddCookie(operatorCookie)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("CSV import: expected %d, got %d: %s", status, response.Code, response.Body.String())
		}
	}
	importRequest(csvHeader+csvRow+fmt.Sprintf("%s,duplicate,%d,%d,in_service,20.000,55.750000,37.610000,\n", vin, model.ID, category.ID), 400)
	var imported bool
	if err := pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM public.cars WHERE vin=$1)", importVIN).Scan(&imported); err != nil || imported {
		t.Fatal("invalid CSV partially committed", err)
	}
	importRequest(csvHeader+csvRow, 201)
	var importedCar catalog.Car
	request("GET", "/api/v1/cars/"+importVIN, nil, operatorCookie, 200, &importedCar)
	if importedCar.MaintenanceNote == nil || *importedCar.MaintenanceNote != "import test" {
		t.Fatal("maintenance note lost in import")
	}
	request("PUT", fmt.Sprintf("/api/v1/car-models/%d", model.ID), modelInput, operatorCookie, 200, nil)
	modelInput.ConsumptionLPer100km = "8.000"
	request("PUT", fmt.Sprintf("/api/v1/car-models/%d", model.ID), modelInput, operatorCookie, 409, nil)
	request("DELETE", categoryPath, nil, adminCookie, 409, nil)
	carInput.FuelL = "45.001"
	request("PUT", "/api/v1/cars/"+vin, carInput, operatorCookie, 409, nil)
	request("GET", "/api/v1/cars?sort=fuel_l&order=desc&limit=1&q="+vin, nil, operatorCookie, 200, nil)
	var audited bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.audit_log WHERE entity_type='cars' AND entity_key=$1 AND actor_user_id=$2 AND request_id IS NOT NULL)`, vin, operator.ID).Scan(&audited); err != nil {
		t.Fatal(err)
	}
	if !audited {
		t.Fatal("car creation has no actor/request audit record")
	}
	request("DELETE", fmt.Sprintf("/api/v1/admin/staff/%d", operator.ID), nil, adminCookie, 204, nil)
	request("GET", "/api/v1/cars", nil, operatorCookie, 403, nil)
	request("PUT", fmt.Sprintf("/api/v1/admin/clients/%d/status", client.ID), map[string]bool{"is_active": false}, adminCookie, 200, nil)
	request("GET", "/api/v1/me", nil, clientCookie, 403, nil)
	request("PUT", fmt.Sprintf("/api/v1/admin/clients/%d/status", client.ID), map[string]bool{"is_active": true}, adminCookie, 200, nil)
	request("GET", "/api/v1/me", nil, clientCookie, 200, nil)
	if err := postgres.WithTransaction(ctx, owner, access.Actor{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE carsharing_owner"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE public.sessions SET expires_at=created_at+interval '1 microsecond' WHERE user_id=$1", client.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	request("GET", "/api/v1/me", nil, clientCookie, 401, nil)
	request("POST", "/api/v1/auth/logout", nil, adminCookie, 204, nil)
	request("GET", "/api/v1/me", nil, adminCookie, 401, nil)
}
