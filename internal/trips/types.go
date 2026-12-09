package trips

import (
	"time"

	"carsharing/internal/apperr"
	"carsharing/internal/validation"
)

type Payment struct {
	ID            int64     `json:"id,string"`
	TripID        int64     `json:"trip_id,string"`
	PaidAt        time.Time `json:"paid_at"`
	AmountKopecks int64     `json:"amount_kopecks"`
}

type Trip struct {
	ID                    int64      `json:"id,string"`
	BookingID             int64      `json:"booking_id,string"`
	UserID                int64      `json:"user_id,string"`
	CarVIN                string     `json:"car_vin"`
	CarRegistrationNumber string     `json:"registration_number"`
	CarBrand              string     `json:"car_brand"`
	CarModelName          string     `json:"car_model_name"`
	TariffPriceID         int64      `json:"tariff_price_id,string"`
	TariffCategoryID      int64      `json:"tariff_category_id,string"`
	PricePerMinuteKopecks int64      `json:"price_per_minute_kopecks"`
	BillingRule           string     `json:"billing_rule"`
	StartedAt             time.Time  `json:"started_at"`
	StartLatitude         float64    `json:"start_latitude"`
	StartLongitude        float64    `json:"start_longitude"`
	StartFuelL            string     `json:"start_fuel_l"`
	ConsumptionLPer100km  string     `json:"consumption_l_per_100km"`
	EndedAt               *time.Time `json:"ended_at"`
	EndLatitude           *float64   `json:"end_latitude"`
	EndLongitude          *float64   `json:"end_longitude"`
	FinishZoneID          *int64     `json:"finish_zone_id,string"`
	DistanceM             *string    `json:"distance_m"`
	FuelUsedL             *string    `json:"fuel_used_l"`
	TotalPriceKopecks     *int64     `json:"total_price_kopecks"`
	BillableMinutes       *int64     `json:"billable_minutes"`
	DurationSeconds       *string    `json:"duration_seconds"`
	Payment               *Payment   `json:"payment"`
}

type Current struct {
	Trip       *Trip     `json:"trip"`
	ServerTime time.Time `json:"server_time"`
}

type FinishInput struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

type finishCommand struct {
	TripID    int64  `json:"trip_id,string"`
	Latitude  string `json:"latitude"`
	Longitude string `json:"longitude"`
}

func (input FinishInput) normalize(id int64) (finishCommand, error) {
	if id <= 0 {
		return finishCommand{}, apperr.Validation("id")
	}
	if !validation.Coordinate(input.Latitude, 90) || !validation.Coordinate(input.Longitude, 180) {
		return finishCommand{}, apperr.Validation("latitude", "longitude")
	}
	return finishCommand{TripID: id, Latitude: validation.CoordinateText(*input.Latitude), Longitude: validation.CoordinateText(*input.Longitude)}, nil
}

func (command finishCommand) matches(trip Trip) bool {
	return trip.EndLatitude != nil && trip.EndLongitude != nil &&
		command.Latitude == validation.CoordinateText(*trip.EndLatitude) && command.Longitude == validation.CoordinateText(*trip.EndLongitude)
}
