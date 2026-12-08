package paging

import (
	"carsharing/internal/apperr"
)

type Query struct {
	Limit  int
	Offset int
	Search string
	Sort   string
	Desc   bool
}

type Page[T any] struct {
	Items  []T   `json:"items"`
	Total  int64 `json:"total"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
}

func Empty[T any](query Query) Page[T] {
	return Page[T]{Items: make([]T, 0), Limit: query.Limit, Offset: query.Offset}
}

// Order принимает только имена из серверного списка, никогда не произвольный SQL клиента.
func (q Query) Order(columns map[string]string, fallback string) (string, error) {
	if q.Limit < 1 || q.Limit > 100 || q.Offset < 0 || q.Offset > 1000000 || len([]rune(q.Search)) > 100 {
		return "", apperr.Validation("limit", "offset", "q")
	}
	name := q.Sort
	if name == "" {
		name = fallback
	}
	column, exists := columns[name]
	if !exists {
		return "", apperr.Validation("sort")
	}
	direction := " ASC"
	if q.Desc {
		direction = " DESC"
	}
	order := column + direction
	identity := "id"
	if _, hasVIN := columns["vin"]; hasVIN {
		identity = "vin"
	}
	if column != identity {
		order += ", " + identity + direction
	}
	return order, nil
}
