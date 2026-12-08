package catalog

import (
	"context"
	"errors"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"

	"github.com/jackc/pgx/v5"
)

type Price struct {
	ID                    int64      `json:"id,string"`
	TariffCategoryID      int64      `json:"tariff_category_id,string"`
	PricePerMinuteKopecks int64      `json:"price_per_minute_kopecks"`
	BillingRule           string     `json:"billing_rule"`
	ValidFrom             time.Time  `json:"valid_from"`
	ValidTo               *time.Time `json:"valid_to"`
	CreatedAt             time.Time  `json:"created_at"`
}

type PriceInput struct {
	PricePerMinuteKopecks int64      `json:"price_per_minute_kopecks"`
	BillingRule           string     `json:"billing_rule"`
	ValidFrom             *time.Time `json:"valid_from"`
}

type NewPriceInput struct {
	PriceInput
	TariffCategoryID int64 `json:"tariff_category_id,string"`
}

type PriceFilter struct {
	paging.Query
	CategoryID int64
	From       *time.Time
	To         *time.Time
}

func (input *PriceInput) normalize() error {
	if input.BillingRule == "" {
		input.BillingRule = "ceil_minute_v1"
	}
	if input.PricePerMinuteKopecks < 1 || input.PricePerMinuteKopecks > 1000000 {
		return apperr.Validation("price_per_minute_kopecks")
	}
	if input.BillingRule != "ceil_minute_v1" {
		return apperr.Validation("billing_rule")
	}
	if input.ValidFrom != nil {
		value := input.ValidFrom.UTC().Truncate(time.Microsecond)
		input.ValidFrom = &value
	}
	return nil
}

func (s *Service) ListPrices(ctx context.Context, actor access.Actor, filter PriceFilter) (paging.Page[Price], error) {
	if err := requireRead(actor, access.Operator, access.Admin); err != nil {
		return paging.Page[Price]{}, err
	}
	if filter.Search != "" || (filter.From != nil && filter.To != nil && !filter.From.Before(*filter.To)) {
		return paging.Page[Price]{}, apperr.Validation("q", "from", "to")
	}
	return s.store.listPrices(ctx, filter)
}

func (s *Service) GetPrice(ctx context.Context, actor access.Actor, id int64) (Price, error) {
	if err := requireRead(actor, access.Operator, access.Admin); err != nil {
		return Price{}, err
	}
	return s.store.getPrice(ctx, id)
}

func (s *Service) CreatePrice(ctx context.Context, actor access.Actor, input NewPriceInput) (Price, error) {
	if err := input.PriceInput.normalize(); err != nil {
		return Price{}, err
	}
	if input.TariffCategoryID <= 0 {
		return Price{}, apperr.Validation("tariff_category_id")
	}
	var price Price
	err := s.withWriteTransaction(ctx, actor, access.Admin, func(tx pgx.Tx) error {
		moment, err := lockCategoryAndTime(ctx, tx, input.TariffCategoryID)
		if err != nil {
			return err
		}
		previous, err := lastPrice(ctx, tx, input.TariffCategoryID)
		hasPrevious := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		starts := moment
		if input.ValidFrom != nil {
			starts = *input.ValidFrom
		}
		if starts.Before(moment) || (hasPrevious && (input.ValidFrom == nil || !starts.After(previous.ValidFrom) || previous.ValidTo != nil)) {
			return apperr.Validation("valid_from")
		}
		if hasPrevious {
			if err := setPriceEnd(ctx, tx, previous.ID, &starts); err != nil {
				return err
			}
		}
		price, err = insertPrice(ctx, tx, input.TariffCategoryID, starts, input.PriceInput)
		return err
	})
	return price, err
}

func (s *Service) UpdatePrice(ctx context.Context, actor access.Actor, id int64, input PriceInput) (Price, error) {
	if err := requireRead(actor, access.Admin); err != nil {
		return Price{}, err
	}
	if err := input.normalize(); err != nil {
		return Price{}, err
	}
	if input.ValidFrom == nil {
		return Price{}, apperr.Validation("valid_from")
	}
	initial, err := s.store.getPrice(ctx, id)
	if err != nil {
		return Price{}, err
	}
	var price Price
	err = s.withWriteTransaction(ctx, actor, access.Admin, func(tx pgx.Tx) error {
		moment, err := lockCategoryAndTime(ctx, tx, initial.TariffCategoryID)
		if err != nil {
			return err
		}
		current, err := editableLastPrice(ctx, tx, id, initial.TariffCategoryID, moment)
		if err != nil {
			return err
		}
		if !input.ValidFrom.After(moment) {
			return apperr.Validation("valid_from")
		}
		previous, err := precedingPrice(ctx, tx, current)
		hasPrevious := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if hasPrevious && !input.ValidFrom.After(previous.ValidFrom) {
			return apperr.Validation("valid_from")
		}
		// Сначала сужаем занятый интервал, затем расширяем соседний: EXCLUDE проверяется немедленно.
		moveLater := input.ValidFrom.After(current.ValidFrom)
		if hasPrevious && !moveLater {
			if err := setPriceEnd(ctx, tx, previous.ID, input.ValidFrom); err != nil {
				return err
			}
		}
		price, err = updatePrice(ctx, tx, id, input)
		if err != nil {
			return err
		}
		if hasPrevious && moveLater {
			return setPriceEnd(ctx, tx, previous.ID, input.ValidFrom)
		}
		return nil
	})
	return price, err
}

func (s *Service) DeletePrice(ctx context.Context, actor access.Actor, id int64) error {
	if err := requireRead(actor, access.Admin); err != nil {
		return err
	}
	initial, err := s.store.getPrice(ctx, id)
	if err != nil {
		return err
	}
	return s.withWriteTransaction(ctx, actor, access.Admin, func(tx pgx.Tx) error {
		moment, err := lockCategoryAndTime(ctx, tx, initial.TariffCategoryID)
		if err != nil {
			return err
		}
		current, err := editableLastPrice(ctx, tx, id, initial.TariffCategoryID, moment)
		if err != nil {
			return err
		}
		previous, err := precedingPrice(ctx, tx, current)
		hasPrevious := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM public.tariff_prices WHERE id = $1", id); err != nil {
			return err
		}
		if hasPrevious {
			return setPriceEnd(ctx, tx, previous.ID, nil)
		}
		return nil
	})
}
