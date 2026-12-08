package catalog

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/postgres"
	"carsharing/internal/validation"

	"github.com/jackc/pgx/v5"
)

type ImportIssue struct {
	Line    int    `json:"line"`
	Field   string `json:"field"`
	Message string `json:"message"`
}
type ImportResult struct {
	Imported int           `json:"imported"`
	Errors   []ImportIssue `json:"errors"`
}
type importedCar struct {
	Line         int     `json:"line"`
	VIN          string  `json:"vin"`
	Registration string  `json:"registration"`
	ModelID      int64   `json:"model_id"`
	CategoryID   int64   `json:"category_id"`
	Fuel         string  `json:"fuel"`
	Status       string  `json:"status"`
	Latitude     string  `json:"latitude"`
	Longitude    string  `json:"longitude"`
	Note         *string `json:"maintenance_note"`
}

func parseImport(reader io.Reader) ([]importedCar, []ImportIssue) {
	parser := csv.NewReader(reader)
	parser.FieldsPerRecord = -1
	header, err := parser.Read()
	if err != nil {
		return nil, []ImportIssue{{1, "header", "Не удалось прочитать заголовок CSV"}}
	}
	if len(header) > 0 {
		header[0] = strings.TrimPrefix(header[0], "\ufeff")
	}
	if strings.Join(header, ",") != "vin,registration_number,model_id,tariff_category_id,status,fuel_l,latitude,longitude,maintenance_note" {
		return nil, []ImportIssue{{1, "header", "Ожидаются 9 столбцов из шаблона CSV"}}
	}
	var cars []importedCar
	issues := make([]ImportIssue, 0)
	seenVIN, seenRegistration := map[string]bool{}, map[string]bool{}
	for record := 1; ; record++ {
		line := record + 1
		row, err := parser.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			var parseError *csv.ParseError
			if errors.As(err, &parseError) {
				line = parseError.StartLine
			}
			issues = append(issues, ImportIssue{line, "csv", "Некорректная строка CSV"})
			break
		}
		if record > 5000 {
			issues = append(issues, ImportIssue{line, "csv", "Допустимо не более 5000 машин"})
			break
		}
		line, _ = parser.FieldPos(0)
		if len(row) != 9 {
			issues = append(issues, ImportIssue{line, "csv", "Ожидаются 9 значений"})
			continue
		}
		model, modelErr := strconv.ParseInt(row[2], 10, 64)
		category, categoryErr := strconv.ParseInt(row[3], 10, 64)
		lat, latErr := strconv.ParseFloat(row[6], 64)
		lng, lngErr := strconv.ParseFloat(row[7], 64)
		if modelErr != nil || categoryErr != nil || model <= 0 || category <= 0 || latErr != nil || lngErr != nil {
			issues = append(issues, ImportIssue{line, "references_or_coordinates", "Проверьте ID модели/категории и координаты"})
			continue
		}
		status := row[4]
		if status == "" {
			status = "in_service"
		}
		input := NewCarInput{VIN: row[0], ModelID: model, CarInput: CarInput{RegistrationNumber: row[1], TariffCategoryID: category, Status: status, FuelL: row[5], Latitude: &lat, Longitude: &lng}}
		if row[8] != "" {
			note := row[8]
			input.MaintenanceNote = &note
		}
		vin, valid := validation.VIN(input.VIN)
		input.VIN = vin
		if err := input.CarInput.normalize(); err != nil || !valid {
			issues = append(issues, ImportIssue{line, "values", "Проверьте VIN, статус, топливо, координаты и заметку"})
			continue
		}
		if seenVIN[vin] || seenRegistration[input.RegistrationNumber] {
			issues = append(issues, ImportIssue{line, "duplicate", "VIN или госномер повторяется внутри пакета"})
			continue
		}
		seenVIN[vin], seenRegistration[input.RegistrationNumber] = true, true
		cars = append(cars, importedCar{Line: line, VIN: vin, Registration: input.RegistrationNumber, ModelID: model, CategoryID: category, Fuel: input.FuelL, Status: input.Status, Latitude: validation.CoordinateText(lat), Longitude: validation.CoordinateText(lng), Note: input.MaintenanceNote})
	}
	if len(cars) == 0 && len(issues) == 0 {
		issues = append(issues, ImportIssue{2, "csv", "Пакет не содержит машин"})
	}
	return cars, issues
}

func (s *Service) Import(ctx context.Context, actor access.Actor, reader io.Reader) (ImportResult, error) {
	if actor.Role != access.Operator {
		return ImportResult{}, apperr.Denied()
	}
	cars, issues := parseImport(reader)
	result := ImportResult{Errors: issues}
	if len(issues) > 0 {
		return result, nil
	}
	payload, err := json.Marshal(cars)
	if err != nil {
		return result, err
	}
	err = postgres.WithTransaction(ctx, s.store.pool, actor, func(tx pgx.Tx) error {
		if err := access.RequireRole(ctx, tx, actor, access.Operator); err != nil {
			return err
		}
		issues, err := validateImportReferences(ctx, tx, cars, payload)
		if err != nil {
			return err
		}
		result.Errors = issues
		if len(issues) > 0 {
			return nil
		}
		if err := insertImportedCars(ctx, tx, payload); err != nil {
			return err
		}
		result.Imported = len(cars)
		return nil
	})
	return result, err
}
