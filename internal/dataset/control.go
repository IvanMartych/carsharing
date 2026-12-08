package dataset

func controlSQL() string {
	return `
INSERT INTO public.car_models(brand,model_name,model_year,transmission,seats,tank_capacity_l,consumption_l_per_100km)
VALUES('Lada','Vesta',2025,'automatic',5,50,8);
INSERT INTO public.tariff_categories(name) VALUES('Контроль');
INSERT INTO public.tariff_prices(tariff_category_id,price_per_minute_kopecks,valid_from,valid_to)
SELECT c.id,v.rate,v.since::timestamptz,v.until::timestamptz FROM public.tariff_categories c CROSS JOIN (VALUES
    (2000,'2026-01-01T00:00:00Z','2026-11-01T10:00:00Z'),
    (3000,'2026-11-01T10:00:00Z','2026-11-01T14:00:00Z'),
    (1000,'2026-11-01T14:00:00Z','2026-11-02T00:00:00Z'),
    (1500,'2026-11-02T00:00:00Z',NULL)
) v(rate,since,until);
INSERT INTO public.finish_zones(name,center_latitude,center_longitude,radius_m) VALUES('Центр',55.75,37.61,5000);
INSERT INTO public.cars(vin,registration_number,model_id,tariff_category_id,fuel_l,latitude,longitude)
SELECT 'XTA'||lpad(i::text,14,'0'),'DEMO-'||i,m.id,c.id,20,55.75,37.61
FROM generate_series(1,3) i CROSS JOIN public.car_models m CROSS JOIN public.tariff_categories c;
CREATE TEMP TABLE seed_events(vin text,started timestamptz) ON COMMIT DROP;
INSERT INTO seed_events VALUES
('XTA00000000000001','2026-11-01T09:00:00Z'),('XTA00000000000001','2026-11-01T13:00:00Z'),
('XTA00000000000002','2026-11-01T15:00:00Z'),('XTA00000000000001','2026-11-02T09:00:00Z');
INSERT INTO public.bookings(user_id,car_vin,created_at,expires_at,status,closed_at)
SELECT u.id,e.vin,e.started-interval '2 minutes',e.started+interval '13 minutes','used',e.started
FROM seed_events e JOIN public.users u ON u.email='client@carsharing.local';
INSERT INTO public.trips(booking_id,tariff_price_id,started_at,start_latitude,start_longitude,start_fuel_l,
    consumption_l_per_100km,ended_at,end_latitude,end_longitude,finish_zone_id,distance_m,fuel_used_l,total_price_kopecks)
SELECT b.id,p.id,b.closed_at,55.75,37.61,20,8,b.closed_at+interval '30 seconds',55.75,37.61,z.id,0,0,p.price_per_minute_kopecks
FROM public.bookings b JOIN public.cars c ON c.vin=b.car_vin
JOIN public.tariff_prices p ON p.tariff_category_id=c.tariff_category_id AND p.valid_from<=b.closed_at AND (p.valid_to IS NULL OR p.valid_to>b.closed_at)
CROSS JOIN public.finish_zones z;
INSERT INTO public.payments(trip_id,paid_at,amount_kopecks) SELECT id,ended_at,total_price_kopecks FROM public.trips;
INSERT INTO public.bookings(user_id,car_vin,created_at,expires_at,status,closed_at)
SELECT u.id,'XTA00000000000002','2026-11-01T17:00:00Z','2026-11-01T17:15:00Z','cancelled','2026-11-01T17:02:00Z'
FROM public.users u WHERE email='client@carsharing.local';
INSERT INTO public.bookings(user_id,car_vin,created_at,expires_at,status,closed_at)
SELECT u.id,'XTA00000000000002','2026-11-02T10:00:00Z','2026-11-02T10:15:00Z','expired','2026-11-02T10:15:00Z'
FROM public.users u WHERE email='client@carsharing.local';
SET CONSTRAINTS ALL IMMEDIATE;
`
}
