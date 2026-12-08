package catalog

import (
	"context"

	"carsharing/internal/apperr"
	"carsharing/internal/paging"

	"github.com/jackc/pgx/v5"
)

const categoryColumns = `id, name, description, is_active, created_at, updated_at`

func scanCategory(row pgx.Row) (Category, error) {
	var category Category
	err := row.Scan(&category.ID, &category.Name, &category.Description, &category.IsActive, &category.CreatedAt, &category.UpdatedAt)
	return category, err
}

func (s *store) getCategory(ctx context.Context, id int64) (Category, error) {
	return scanCategory(s.pool.QueryRow(ctx, "SELECT "+categoryColumns+" FROM public.tariff_categories WHERE id = $1", id))
}

func (s *store) listCategories(ctx context.Context, filter ActiveFilter) (paging.Page[Category], error) {
	result := paging.Empty[Category](filter.Query)
	order, err := filter.Query.Order(map[string]string{"id": "id", "name": "name", "created_at": "created_at"}, "id")
	if err != nil {
		return result, err
	}
	condition := ` WHERE ($1 = '' OR strpos(lower(name), lower($1)) > 0) AND ($2::boolean IS NULL OR is_active = $2) AND (NOT $3::boolean OR is_active)`
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM public.tariff_categories"+condition, filter.Search, filter.IsActive, filter.clientOnly).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := s.pool.Query(ctx, "SELECT "+categoryColumns+" FROM public.tariff_categories"+condition+" ORDER BY "+order+" LIMIT $4 OFFSET $5", filter.Search, filter.IsActive, filter.clientOnly, filter.Limit, filter.Offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		category, err := scanCategory(rows)
		if err != nil {
			return result, err
		}
		result.Items = append(result.Items, category)
	}
	return result, rows.Err()
}

func insertCategory(ctx context.Context, tx pgx.Tx, input CategoryInput) (Category, error) {
	return scanCategory(tx.QueryRow(ctx, `
INSERT INTO public.tariff_categories (name, description, is_active)
VALUES ($1, $2, $3) RETURNING `+categoryColumns, input.Name, input.Description, *input.IsActive))
}

func updateCategory(ctx context.Context, tx pgx.Tx, id int64, input CategoryInput) (Category, error) {
	return scanCategory(tx.QueryRow(ctx, `
UPDATE public.tariff_categories SET name = $2, description = $3, is_active = $4
WHERE id = $1 RETURNING `+categoryColumns, id, input.Name, input.Description, *input.IsActive))
}

func deleteCategory(ctx context.Context, tx pgx.Tx, id int64) error {
	result, err := tx.Exec(ctx, "DELETE FROM public.tariff_categories WHERE id = $1", id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return apperr.Missing()
	}
	return nil
}
