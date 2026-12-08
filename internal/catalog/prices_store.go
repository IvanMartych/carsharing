package catalog

import (
	"context"
	"time"

	"carsharing/internal/apperr"
	"carsharing/internal/paging"

	"github.com/jackc/pgx/v5"
)

const priceColumns = `id, tariff_category_id, price_per_minute_kopecks, billing_rule, valid_from, valid_to, created_at`

func scanPrice(row pgx.Row) (Price, error) {
	var price Price
	err := row.Scan(&price.ID, &price.TariffCategoryID, &price.PricePerMinuteKopecks, &price.BillingRule, &price.ValidFrom, &price.ValidTo, &price.CreatedAt)
	return price, err
}

func (s *store) getPrice(ctx context.Context, id int64) (Price, error) {
	return scanPrice(s.pool.QueryRow(ctx, "SELECT "+priceColumns+" FROM public.tariff_prices WHERE id = $1", id))
}

func (s *store) listPrices(ctx context.Context, filter PriceFilter) (paging.Page[Price], error) {
	result := paging.Empty[Price](filter.Query)
	order, err := filter.Order(map[string]string{"id": "id", "valid_from": "valid_from", "price_per_minute_kopecks": "price_per_minute_kopecks"}, "id")
	if err != nil {
		return result, err
	}
	condition := ` WHERE ($1::bigint = 0 OR tariff_category_id = $1)
		AND ($2::timestamptz IS NULL OR valid_to IS NULL OR valid_to > $2)
		AND ($3::timestamptz IS NULL OR valid_from < $3)`
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM public.tariff_prices"+condition, filter.CategoryID, filter.From, filter.To).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := s.pool.Query(ctx, "SELECT "+priceColumns+" FROM public.tariff_prices"+condition+" ORDER BY "+order+" LIMIT $4 OFFSET $5",
		filter.CategoryID, filter.From, filter.To, filter.Limit, filter.Offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		price, err := scanPrice(rows)
		if err != nil {
			return result, err
		}
		result.Items = append(result.Items, price)
	}
	return result, rows.Err()
}

func lockCategoryAndTime(ctx context.Context, tx pgx.Tx, categoryID int64) (time.Time, error) {
	var id int64
	if err := tx.QueryRow(ctx, "SELECT id FROM public.tariff_categories WHERE id = $1 FOR UPDATE", categoryID).Scan(&id); err != nil {
		return time.Time{}, err
	}
	var moment time.Time
	err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&moment)
	return moment, err
}

func lastPrice(ctx context.Context, tx pgx.Tx, categoryID int64) (Price, error) {
	return scanPrice(tx.QueryRow(ctx, "SELECT "+priceColumns+" FROM public.tariff_prices WHERE tariff_category_id = $1 ORDER BY valid_from DESC LIMIT 1 FOR UPDATE", categoryID))
}

func precedingPrice(ctx context.Context, tx pgx.Tx, current Price) (Price, error) {
	return scanPrice(tx.QueryRow(ctx, "SELECT "+priceColumns+" FROM public.tariff_prices WHERE tariff_category_id = $1 AND valid_from < $2 ORDER BY valid_from DESC LIMIT 1 FOR UPDATE", current.TariffCategoryID, current.ValidFrom))
}

func editableLastPrice(ctx context.Context, tx pgx.Tx, id, categoryID int64, moment time.Time) (Price, error) {
	price, err := lastPrice(ctx, tx, categoryID)
	if err != nil {
		return Price{}, err
	}
	var used bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM public.trips WHERE tariff_price_id = $1)", id).Scan(&used); err != nil {
		return Price{}, err
	}
	if price.ID != id || price.ValidTo != nil || !price.ValidFrom.After(moment) || used {
		return Price{}, &apperr.Error{Kind: apperr.Conflict, Code: "PRICE_VERSION_LOCKED", Message: "Изменять или удалять можно только последнюю будущую неиспользованную цену"}
	}
	return price, nil
}

func setPriceEnd(ctx context.Context, tx pgx.Tx, id int64, end *time.Time) error {
	_, err := tx.Exec(ctx, "UPDATE public.tariff_prices SET valid_to = $2 WHERE id = $1", id, end)
	return err
}

func insertPrice(ctx context.Context, tx pgx.Tx, categoryID int64, starts time.Time, input PriceInput) (Price, error) {
	return scanPrice(tx.QueryRow(ctx, `
		INSERT INTO public.tariff_prices (tariff_category_id, price_per_minute_kopecks, billing_rule, valid_from)
		VALUES ($1, $2, $3, $4) RETURNING `+priceColumns, categoryID, input.PricePerMinuteKopecks, input.BillingRule, starts))
}

func updatePrice(ctx context.Context, tx pgx.Tx, id int64, input PriceInput) (Price, error) {
	return scanPrice(tx.QueryRow(ctx, `
		UPDATE public.tariff_prices SET price_per_minute_kopecks = $2, billing_rule = $3, valid_from = $4
		WHERE id = $1 RETURNING `+priceColumns, id, input.PricePerMinuteKopecks, input.BillingRule, *input.ValidFrom))
}
