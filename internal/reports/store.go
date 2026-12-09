package reports

import (
	"context"
	"encoding/json"

	"carsharing/internal/paging"
)

const reportParameters = `WITH parameters AS MATERIALIZED (
	SELECT $1::timestamptz AS since,$2::timestamptz AS until,$3::integer AS minimum
), result AS (`

func (s *Service) queryReport(ctx context.Context, name, query string, filter Filter) (Snapshot, error) {
	result := Snapshot{Page: paging.Empty[json.RawMessage](filter.Query)}
	var body []byte
	err := s.pool.QueryRow(ctx, reportParameters+query+`), page AS (
		SELECT row_to_json(result) AS item FROM result LIMIT $4 OFFSET $5
	) SELECT (SELECT count(*) FROM result),coalesce((SELECT json_agg(item) FROM page),'[]'::json),
		(SELECT refreshed_at FROM public.report_refresh_state WHERE name='daily_car_stats' AND $6='snapshot')`,
		filter.From, filter.To, filter.Minimum, filter.Limit, filter.Offset, name).Scan(&result.Total, &body, &result.RefreshedAt)
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(body, &result.Items)
	return result, err
}

func (s *Service) readPage(ctx context.Context, query paging.Query, sql string, args ...any) (paging.Page[json.RawMessage], error) {
	result := paging.Empty[json.RawMessage](query)
	var body []byte
	if err := s.pool.QueryRow(ctx, sql, args...).Scan(&result.Total, &body); err != nil {
		return result, err
	}
	if err := json.Unmarshal(body, &result.Items); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Service) clientHistory(ctx context.Context, userID int64, filter Filter) (paging.Page[json.RawMessage], error) {
	order, err := filter.Order(map[string]string{"id": "filtered.trip_id", "ended_at": "ended_at", "total_price_kopecks": "total_price_kopecks"}, "ended_at")
	if err != nil {
		return paging.Page[json.RawMessage]{}, err
	}
	// Проекция приводит bigint-идентификаторы к строкам до JSON.
	return s.readPage(ctx, filter.Query, `WITH filtered AS (
		SELECT t.trip_id,t.booking_id,t.car_vin,t.started_at,t.ended_at,t.tariff_category_id,t.price_per_minute_kopecks,
			t.total_price_kopecks,t.distance_m,t.fuel_used_l,t.billable_minutes,t.payment_id,t.amount_kopecks,
			c.registration_number,m.brand,m.model_name
		FROM public.v_trip_details t JOIN public.cars c ON c.vin=t.car_vin
		JOIN public.car_models m ON m.id=c.model_id
		WHERE t.user_id=$1 AND t.ended_at>=$2 AND t.ended_at<$3
			AND ($4='' OR strpos(lower(t.car_vin || ' ' || c.registration_number || ' ' || m.brand || ' ' || m.model_name),lower($4))>0)
	), page AS (SELECT trip_id::text AS id,booking_id::text,car_vin,registration_number,brand AS car_brand,model_name AS car_model_name,started_at,ended_at,tariff_category_id::text,
		price_per_minute_kopecks,total_price_kopecks,distance_m::text,fuel_used_l::text,billable_minutes,payment_id::text,amount_kopecks
		FROM filtered ORDER BY `+order+` LIMIT $5 OFFSET $6)
	SELECT (SELECT count(*) FROM filtered),coalesce((SELECT json_agg(row_to_json(page)) FROM page),'[]'::json)`,
		userID, filter.From, filter.To, filter.Search, filter.Limit, filter.Offset)
}

func (s *Service) carHistory(ctx context.Context, vin string, filter Filter) (paging.Page[json.RawMessage], error) {
	order, err := filter.Order(map[string]string{"id": "booking_id", "created_at": "created_at"}, "created_at")
	if err != nil {
		return paging.Page[json.RawMessage]{}, err
	}
	return s.readPage(ctx, filter.Query, `WITH filtered AS (
		SELECT booking_id,user_id,car_vin,created_at,expires_at,booking_status,closed_at,trip_id,started_at,ended_at,total_price_kopecks,payment_id,amount_kopecks
		FROM public.v_car_orders WHERE car_vin=$1 AND created_at>=$2 AND created_at<$3
	), page AS (SELECT booking_id::text AS id,user_id::text,car_vin,created_at,expires_at,booking_status,closed_at,
		trip_id::text,started_at,ended_at,total_price_kopecks,payment_id::text,amount_kopecks
		FROM filtered ORDER BY `+order+` LIMIT $4 OFFSET $5)
	SELECT (SELECT count(*) FROM filtered),coalesce((SELECT json_agg(row_to_json(page)) FROM page),'[]'::json)`, vin, filter.From, filter.To, filter.Limit, filter.Offset)
}

func (s *Service) audit(ctx context.Context, filter AuditFilter) (paging.Page[json.RawMessage], error) {
	order, err := filter.Order(map[string]string{"id": "filtered.id", "changed_at": "changed_at"}, "changed_at")
	if err != nil {
		return paging.Page[json.RawMessage]{}, err
	}
	return s.readPage(ctx, filter.Query, `WITH filtered AS (
		SELECT id,entity_type,entity_key,operation,changed_at,actor_user_id,request_id,old_data,new_data FROM public.audit_log
		WHERE changed_at>=$1 AND changed_at<$2 AND ($3='' OR entity_type=$3) AND ($4='' OR operation=$4)
			AND ($5::bigint=0 OR actor_user_id=$5) AND ($6='' OR strpos(lower(entity_key),lower($6))>0)
	), page AS (SELECT id::text,entity_type,entity_key,operation,changed_at,actor_user_id::text,request_id,old_data,new_data
		FROM filtered ORDER BY `+order+` LIMIT $7 OFFSET $8)
	SELECT (SELECT count(*) FROM filtered),coalesce((SELECT json_agg(row_to_json(page)) FROM page),'[]'::json)`,
		filter.From, filter.To, filter.Entity, filter.Operation, filter.ActorID, filter.Search, filter.Limit, filter.Offset)
}
