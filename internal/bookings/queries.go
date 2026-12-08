package bookings

import (
	"context"
	"time"

	"carsharing/internal/access"
	"carsharing/internal/apperr"
	"carsharing/internal/paging"
)

// GET отражает фактический срок, даже когда фоновая задача ещё не обновила строку.
const effectiveBookingsSQL = `
	WITH moment AS MATERIALIZED (SELECT clock_timestamp() AS checked), effective AS (
		SELECT id,user_id,car_vin,created_at,expires_at,
			CASE WHEN status='active' AND expires_at<=checked THEN 'expired' ELSE status END AS status,
			CASE WHEN status='active' AND expires_at<=checked THEN expires_at ELSE closed_at END AS closed_at
		FROM public.bookings,moment WHERE user_id=$1
	)
`

type Filter struct {
	paging.Query
	Status string
}
type Current struct {
	Booking    *Booking  `json:"booking"`
	ServerTime time.Time `json:"server_time"`
}

func (s *Service) getOwned(ctx context.Context, userID, id int64) (Booking, error) {
	return scanBooking(s.pool.QueryRow(ctx, effectiveBookingsSQL+" SELECT "+bookingColumns+" FROM effective WHERE id=$2", userID, id))
}

func (s *Service) Get(ctx context.Context, actor access.Actor, id int64) (Booking, error) {
	if err := clientOnly(actor); err != nil {
		return Booking{}, err
	}
	return s.getOwned(ctx, actor.UserID, id)
}

func (s *Service) Current(ctx context.Context, actor access.Actor) (Current, error) {
	if err := clientOnly(actor); err != nil {
		return Current{}, err
	}
	var result Current
	var booking Booking
	// LEFT JOIN гарантирует строку server_time даже при отсутствии текущей брони.
	var id *int64
	var userID *int64
	var vin, status *string
	var created, expires *time.Time
	err := s.pool.QueryRow(ctx, effectiveBookingsSQL+`
		SELECT checked,b.id,b.user_id,b.car_vin,b.created_at,b.expires_at,b.status,b.closed_at
		FROM moment LEFT JOIN effective b ON b.status='active'
	`, actor.UserID).Scan(&result.ServerTime, &id, &userID, &vin, &created, &expires, &status, &booking.ClosedAt)
	if err != nil {
		return result, err
	}
	if id != nil {
		booking.ID, booking.UserID, booking.CarVIN, booking.CreatedAt, booking.ExpiresAt, booking.Status = *id, *userID, *vin, *created, *expires, *status
		result.Booking = &booking
	}
	return result, nil
}

func (s *Service) List(ctx context.Context, actor access.Actor, filter Filter) (paging.Page[Booking], error) {
	result := paging.Empty[Booking](filter.Query)
	if err := clientOnly(actor); err != nil {
		return result, err
	}
	if filter.Status != "" && filter.Status != "active" && filter.Status != "expired" && filter.Status != "cancelled" && filter.Status != "used" {
		return result, apperr.Validation("status")
	}
	order, err := filter.Order(map[string]string{"id": "id", "created_at": "created_at", "expires_at": "expires_at"}, "id")
	if err != nil {
		return result, err
	}
	condition := ` WHERE ($2='' OR status=$2) AND ($3='' OR strpos(lower(car_vin),lower($3))>0)`
	if err := s.pool.QueryRow(ctx, effectiveBookingsSQL+" SELECT count(*) FROM effective"+condition, actor.UserID, filter.Status, filter.Search).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := s.pool.Query(ctx, effectiveBookingsSQL+" SELECT "+bookingColumns+" FROM effective"+condition+" ORDER BY "+order+" LIMIT $4 OFFSET $5", actor.UserID, filter.Status, filter.Search, filter.Limit, filter.Offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		booking, err := scanBooking(rows)
		if err != nil {
			return result, err
		}
		result.Items = append(result.Items, booking)
	}
	return result, rows.Err()
}
