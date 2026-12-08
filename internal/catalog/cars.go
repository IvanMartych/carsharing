package catalog

import (
	"context"
	"strings"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"
	"carsharing/internal/validation"

	"github.com/jackc/pgx/v5"
)

type Car struct {
	VIN                string     `json:"vin"`
	RegistrationNumber string     `json:"registration_number"`
	ModelID            int64      `json:"model_id,string"`
	TariffCategoryID   int64      `json:"tariff_category_id,string"`
	Status             string     `json:"status"`
	FuelL              string     `json:"fuel_l"`
	Latitude           float64    `json:"latitude"`
	Longitude          float64    `json:"longitude"`
	LocationUpdatedAt  time.Time  `json:"location_updated_at"`
	UnavailableUntil   *time.Time `json:"unavailable_until"`
	MaintenanceNote    *string    `json:"maintenance_note"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type CarInput struct {
	RegistrationNumber string     `json:"registration_number"`
	TariffCategoryID   int64      `json:"tariff_category_id,string"`
	Status             string     `json:"status"`
	FuelL              string     `json:"fuel_l"`
	Latitude           *float64   `json:"latitude"`
	Longitude          *float64   `json:"longitude"`
	UnavailableUntil   *time.Time `json:"unavailable_until"`
	MaintenanceNote    *string    `json:"maintenance_note"`
}

type NewCarInput struct {
	CarInput
	VIN     string `json:"vin"`
	ModelID int64  `json:"model_id,string"`
}

type CarFilter struct {
	paging.Query
	Status     string
	ModelID    int64
	CategoryID int64
}

func (input *CarInput) normalize() error {
	input.RegistrationNumber = strings.ToUpper(strings.TrimSpace(input.RegistrationNumber))
	var fields []string
	if input.MaintenanceNote != nil && len([]rune(*input.MaintenanceNote)) > 2000 {
		fields = append(fields, "maintenance_note")
	}
	if !validation.Text(input.RegistrationNumber, 16) {
		fields = append(fields, "registration_number")
	}
	if input.TariffCategoryID <= 0 {
		fields = append(fields, "tariff_category_id")
	}
	if input.Status != "in_service" && input.Status != "maintenance" && input.Status != "retired" {
		fields = append(fields, "status")
	}
	if !validation.Milli(input.FuelL, 0, 200000) {
		fields = append(fields, "fuel_l")
	}
	if !validation.Coordinate(input.Latitude, 90) {
		fields = append(fields, "latitude")
	}
	if !validation.Coordinate(input.Longitude, 180) {
		fields = append(fields, "longitude")
	}
	if len(fields) > 0 {
		return apperr.Validation(fields...)
	}
	return nil
}

func (s *Service) ListCars(ctx context.Context, actor access.Actor, filter CarFilter) (paging.Page[Car], error) {
	if err := requireRead(actor, access.Operator, access.Admin); err != nil {
		return paging.Page[Car]{}, err
	}
	if filter.Status != "" && filter.Status != "in_service" && filter.Status != "maintenance" && filter.Status != "retired" {
		return paging.Page[Car]{}, apperr.Validation("status")
	}
	return s.store.listCars(ctx, filter)
}

func (s *Service) GetCar(ctx context.Context, actor access.Actor, vin string) (Car, error) {
	if err := requireRead(actor, access.Operator, access.Admin); err != nil {
		return Car{}, err
	}
	return s.store.getCar(ctx, vin)
}

func (s *Service) CreateCar(ctx context.Context, actor access.Actor, input NewCarInput) (Car, error) {
	if err := input.CarInput.normalize(); err != nil {
		return Car{}, err
	}
	vin, valid := validation.VIN(input.VIN)
	if !valid || input.ModelID <= 0 {
		return Car{}, apperr.Validation("vin", "model_id")
	}
	input.VIN = vin
	var car Car
	err := s.withWriteTransaction(ctx, actor, access.Operator, func(tx pgx.Tx) error {
		var err error
		car, err = insertCar(ctx, tx, input)
		return err
	})
	return car, err
}

func (s *Service) UpdateCar(ctx context.Context, actor access.Actor, vin string, input CarInput) (Car, error) {
	if err := input.normalize(); err != nil {
		return Car{}, err
	}
	var car Car
	err := s.withWriteTransaction(ctx, actor, access.Operator, func(tx pgx.Tx) error {
		if err := lockFreeCar(ctx, tx, vin); err != nil {
			return err
		}
		var err error
		car, err = updateCar(ctx, tx, vin, input)
		return err
	})
	return car, err
}

func (s *Service) DeleteCar(ctx context.Context, actor access.Actor, vin string) error {
	return s.withWriteTransaction(ctx, actor, access.Operator, func(tx pgx.Tx) error {
		if err := lockFreeCar(ctx, tx, vin); err != nil {
			return err
		}
		return deleteCar(ctx, tx, vin)
	})
}
