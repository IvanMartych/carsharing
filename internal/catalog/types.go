package catalog

import (
	"strings"
	"time"

	"carsharing/internal/apperr"
	"carsharing/internal/validation"
)

type Model struct {
	ID                   int64     `json:"id,string"`
	Brand                string    `json:"brand"`
	ModelName            string    `json:"model_name"`
	ModelYear            int16     `json:"model_year"`
	Transmission         string    `json:"transmission"`
	Seats                int16     `json:"seats"`
	TankCapacityL        string    `json:"tank_capacity_l"`
	ConsumptionLPer100km string    `json:"consumption_l_per_100km"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type ModelInput struct {
	Brand                string `json:"brand"`
	ModelName            string `json:"model_name"`
	ModelYear            int16  `json:"model_year"`
	Transmission         string `json:"transmission"`
	Seats                int16  `json:"seats"`
	TankCapacityL        string `json:"tank_capacity_l"`
	ConsumptionLPer100km string `json:"consumption_l_per_100km"`
}

func (input *ModelInput) normalize() error {
	input.Brand, input.ModelName = strings.TrimSpace(input.Brand), strings.TrimSpace(input.ModelName)
	var fields []string
	if !validation.Text(input.Brand, 80) {
		fields = append(fields, "brand")
	}
	if !validation.Text(input.ModelName, 100) {
		fields = append(fields, "model_name")
	}
	if input.ModelYear < 1980 || input.ModelYear > 2100 {
		fields = append(fields, "model_year")
	}
	if input.Transmission != "automatic" && input.Transmission != "manual" {
		fields = append(fields, "transmission")
	}
	if input.Seats < 1 || input.Seats > 9 {
		fields = append(fields, "seats")
	}
	if !validation.Milli(input.TankCapacityL, 1, 200000) {
		fields = append(fields, "tank_capacity_l")
	}
	if !validation.Milli(input.ConsumptionLPer100km, 1, 100000) {
		fields = append(fields, "consumption_l_per_100km")
	}
	if len(fields) > 0 {
		return apperr.Validation(fields...)
	}
	return nil
}

type Category struct {
	ID          int64     `json:"id,string"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	IsActive    bool      `json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CategoryInput struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	IsActive    *bool   `json:"is_active"`
}

func (input *CategoryInput) normalize() error {
	input.Name = strings.TrimSpace(input.Name)
	if !validation.Text(input.Name, 80) || input.IsActive == nil {
		return apperr.Validation("name", "is_active")
	}
	if input.Description != nil && len([]rune(*input.Description)) > 2000 {
		return apperr.Validation("description")
	}
	return nil
}

type Zone struct {
	ID              int64     `json:"id,string"`
	Name            string    `json:"name"`
	CenterLatitude  float64   `json:"center_latitude"`
	CenterLongitude float64   `json:"center_longitude"`
	RadiusM         string    `json:"radius_m"`
	IsActive        bool      `json:"is_active"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type ZoneInput struct {
	Name            string   `json:"name"`
	CenterLatitude  *float64 `json:"center_latitude"`
	CenterLongitude *float64 `json:"center_longitude"`
	RadiusM         string   `json:"radius_m"`
	IsActive        *bool    `json:"is_active"`
}

func (input *ZoneInput) normalize() error {
	input.Name = strings.TrimSpace(input.Name)
	var fields []string
	if !validation.Text(input.Name, 100) {
		fields = append(fields, "name")
	}
	if !validation.Coordinate(input.CenterLatitude, 90) {
		fields = append(fields, "center_latitude")
	}
	if !validation.Coordinate(input.CenterLongitude, 180) {
		fields = append(fields, "center_longitude")
	}
	if !validation.Milli(input.RadiusM, 1000, 50000000) {
		fields = append(fields, "radius_m")
	}
	if input.IsActive == nil {
		fields = append(fields, "is_active")
	}
	if len(fields) > 0 {
		return apperr.Validation(fields...)
	}
	return nil
}
