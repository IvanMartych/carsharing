package reports

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/config"
	"carsharing/internal/paging"
	"carsharing/internal/postgres"
)

func TestClosedQueryList(t *testing.T) {
	if _, err := QuerySQL("../users"); err == nil {
		t.Fatal("untrusted query name accepted")
	}
	for _, name := range []string{"revenue", "ranking", "conversion", "clients", "dynamics", "snapshot"} {
		if sql, err := QuerySQL(name); err != nil || sql == "" {
			t.Fatal(name, err)
		}
	}
}

func TestKnownAnalyticsIntegration(t *testing.T) {
	if os.Getenv("RUN_REPORT_TESTS") != "1" {
		t.Skip("set RUN_REPORT_TESTS=1 after loading the control profile")
	}
	if err := config.LoadEnvFile("../../.env"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := postgres.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var control bool
	if err := pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM public.data_load_runs WHERE profile='control')").Scan(&control); err != nil || !control {
		t.Fatal("load control profile before checking known analytics")
	}
	service, err := NewService(pool)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	until := from.AddDate(0, 0, 2)
	filter := Filter{Query: paging.Query{Limit: 100}, From: &from, To: &until}
	actor := access.Actor{Role: access.Admin}
	revenue, err := service.Report(ctx, actor, "revenue", filter)
	if err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, item := range revenue.Items {
		var row struct {
			Revenue int64 `json:"revenue_kopecks"`
		}
		if err := json.Unmarshal(item, &row); err != nil {
			t.Fatal(err)
		}
		sum += row.Revenue
	}
	if revenue.Total != 2 || sum != 7500 {
		t.Fatalf("Q04: rows=%d revenue=%d", revenue.Total, sum)
	}
	ranking, err := service.Report(ctx, actor, "ranking", filter)
	if err != nil {
		t.Fatal(err)
	}
	var first struct {
		VIN     string `json:"vin"`
		Revenue int64  `json:"revenue_kopecks"`
	}
	if len(ranking.Items) != 3 {
		t.Fatal("Q05 lost a zero-use car")
	}
	if err := json.Unmarshal(ranking.Items[0], &first); err != nil {
		t.Fatal(err)
	}
	if first.VIN != "XTA00000000000001" || first.Revenue != 6500 {
		t.Fatal("Q05 ranking differs from known result")
	}
	conversion, err := service.Report(ctx, actor, "conversion", filter)
	if err != nil {
		t.Fatal(err)
	}
	var bookings, used, cancelled, expired int64
	for _, item := range conversion.Items {
		var row struct {
			Bookings  int64 `json:"bookings"`
			Used      int64 `json:"used"`
			Cancelled int64 `json:"cancelled"`
			Expired   int64 `json:"expired"`
		}
		if err := json.Unmarshal(item, &row); err != nil {
			t.Fatal(err)
		}
		bookings += row.Bookings
		used += row.Used
		cancelled += row.Cancelled
		expired += row.Expired
	}
	if bookings != 6 || used != 4 || cancelled != 1 || expired != 1 {
		t.Fatal("Q06 conversion differs from known cohort")
	}
	var clientID int64
	if err := pool.QueryRow(ctx, "SELECT id FROM public.users WHERE email='client@carsharing.local'").Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	history, err := service.ClientHistory(ctx, access.Actor{UserID: clientID, Role: access.Client}, filter)
	if err != nil {
		t.Fatal(err)
	}
	if history.Total != 4 {
		t.Fatalf("client history returned %d trips", history.Total)
	}
	var firstTrip struct {
		RegistrationNumber string `json:"registration_number"`
		Brand              string `json:"car_brand"`
		Model              string `json:"car_model_name"`
	}
	if err := json.Unmarshal(history.Items[0], &firstTrip); err != nil {
		t.Fatal(err)
	}
	if firstTrip.RegistrationNumber == "" || firstTrip.Brand != "Lada" || firstTrip.Model != "Vesta" {
		t.Fatalf("client history lacks car identity: %+v", firstTrip)
	}
}

func TestReportsAreAdminOnly(t *testing.T) {
	service := &Service{}
	for _, role := range []access.Role{access.Client, access.Operator} {
		if _, err := service.Report(context.Background(), access.Actor{Role: role}, "revenue", Filter{}); err == nil {
			t.Fatalf("%s read admin reports", role)
		}
	}
}
