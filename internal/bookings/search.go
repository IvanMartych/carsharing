package bookings

import (
	"context"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"
	"carsharing/internal/validation"
)

type SearchFilter struct {
	paging.Query
	Latitude            *float64
	Longitude           *float64
	RadiusM             string
	CategoryID          int64
	Transmission        string
	MinimumSeats        int
	MaximumPriceKopecks int64
}

type AvailableCar struct {
	VIN                   string  `json:"vin"`
	RegistrationNumber    string  `json:"registration_number"`
	Brand                 string  `json:"brand"`
	ModelName             string  `json:"model_name"`
	ModelYear             int16   `json:"model_year"`
	Transmission          string  `json:"transmission"`
	Seats                 int16   `json:"seats"`
	TariffCategoryID      int64   `json:"tariff_category_id,string"`
	CategoryName          string  `json:"category_name"`
	FuelL                 string  `json:"fuel_l"`
	Latitude              float64 `json:"latitude"`
	Longitude             float64 `json:"longitude"`
	TariffPriceID         int64   `json:"tariff_price_id,string"`
	PricePerMinuteKopecks int64   `json:"price_per_minute_kopecks"`
	BillingRule           string  `json:"billing_rule"`
	DistanceM             string  `json:"distance_m"`
}

type SearchResult struct {
	paging.Page[AvailableCar]
	CheckedAt time.Time `json:"checked_at"`
}

func (filter *SearchFilter) normalize() error {
	if filter.RadiusM == "" {
		filter.RadiusM = "5000"
	}
	if !validation.Coordinate(filter.Latitude, 90) || !validation.Coordinate(filter.Longitude, 180) {
		return apperr.Validation("latitude", "longitude")
	}
	if !validation.Milli(filter.RadiusM, 100000, 50000000) {
		return apperr.Validation("radius_m")
	}
	if filter.CategoryID < 0 || filter.MinimumSeats < 0 || filter.MinimumSeats > 9 || filter.MaximumPriceKopecks < 0 || filter.MaximumPriceKopecks > 1000000 {
		return apperr.Validation("tariff_category_id", "min_seats", "max_price_kopecks")
	}
	if filter.Transmission != "" && filter.Transmission != "automatic" && filter.Transmission != "manual" {
		return apperr.Validation("transmission")
	}
	return nil
}

func (s *Service) Search(ctx context.Context, actor access.Actor, filter SearchFilter) (SearchResult, error) {
	if !access.Allowed(actor.Role, access.Client, access.Operator, access.Admin) {
		return SearchResult{}, apperr.Denied()
	}
	if err := filter.normalize(); err != nil {
		return SearchResult{}, err
	}
	order, err := filter.Order(map[string]string{"vin": "vin", "distance_m": "eligible.distance_m", "price_per_minute_kopecks": "price_per_minute_kopecks"}, "distance_m")
	if err != nil {
		return SearchResult{}, err
	}
	return s.search(ctx, filter, order)
}
