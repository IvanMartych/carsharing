package dataset

func demoSQL() string {
	return `
CREATE TEMP TABLE seed_settings AS SELECT %s::timestamptz AS anchor,%d::integer AS trips,%d::bigint AS seed,%d::integer AS cars;
INSERT INTO public.car_models(brand,model_name,model_year,transmission,seats,tank_capacity_l,consumption_l_per_100km)
VALUES('Lada','Vesta',2025,'automatic',5,50,8),('Kia','Rio',2024,'automatic',5,45,7);
INSERT INTO public.tariff_categories(name,description) VALUES('Эконом','Городские поездки'),('Комфорт','Повышенный комфорт');
INSERT INTO public.tariff_prices(tariff_category_id,price_per_minute_kopecks,valid_from,valid_to)
SELECT c.id,CASE WHEN c.name='Эконом' THEN 900 ELSE 1300 END,s.anchor-interval '400 days',s.anchor-interval '30 days'
FROM public.tariff_categories c CROSS JOIN seed_settings s;
INSERT INTO public.tariff_prices(tariff_category_id,price_per_minute_kopecks,valid_from,valid_to)
SELECT c.id,CASE WHEN c.name='Эконом' THEN 1000 ELSE 1500 END,s.anchor-interval '30 days',s.anchor+interval '7 days'
FROM public.tariff_categories c CROSS JOIN seed_settings s;
INSERT INTO public.tariff_prices(tariff_category_id,price_per_minute_kopecks,valid_from)
SELECT c.id,CASE WHEN c.name='Эконом' THEN 1200 ELSE 1700 END,s.anchor+interval '7 days'
FROM public.tariff_categories c CROSS JOIN seed_settings s;
INSERT INTO public.finish_zones(name,center_latitude,center_longitude,radius_m)
VALUES('Центр',55.75,37.61,5000),('Север',55.80,37.61,5000);
INSERT INTO public.cars(vin,registration_number,model_id,tariff_category_id,status,fuel_l,latitude,longitude,unavailable_until)
SELECT 'XTA'||lpad(i::text,14,'0'),'D'||lpad(i::text,8,'0'),m.id,c.id,
    CASE WHEN mod(i,17)=0 THEN 'maintenance' ELSE 'in_service' END,
    CASE WHEN mod(i,13)=0 THEN 4 ELSE 30 END,55.75+mod(i,50)*0.0001,37.61+mod(i,37)*0.0001,
    CASE WHEN mod(i,19)=0 THEN s.anchor+interval '3 days' ELSE NULL END
FROM seed_settings s CROSS JOIN LATERAL generate_series(1,s.cars) i
JOIN public.car_models m ON m.model_name=CASE WHEN mod(i,2)=0 THEN 'Rio' ELSE 'Vesta' END
JOIN public.tariff_categories c ON c.name=CASE WHEN mod(i,2)=0 THEN 'Комфорт' ELSE 'Эконом' END;
CREATE TEMP TABLE seed_events AS
SELECT i,'XTA'||lpad((mod(i-1,greatest(1,s.cars*4/5))+1)::text,14,'0') AS vin,
    (SELECT id FROM public.users WHERE email=CASE WHEN mod(i-1,least(400,s.trips))+1=1 THEN 'client@carsharing.local'
        ELSE 'client'||(mod(i-1,least(400,s.trips))+1)||'@dataset.local' END) AS user_id,
    -- При увеличении набора сдвигаем начало назад: вся история остаётся в прошлом.
    s.anchor-interval '14 days'
        -greatest(0,(s.trips-1)/greatest(1,s.cars*4/5)-240)*interval '1 hour'
        +((i-1)/greatest(1,s.cars*4/5))*interval '1 hour' AS started,
    (1+mod(i+mod(s.seed,1000000),15))::integer AS minutes
FROM seed_settings s CROSS JOIN LATERAL generate_series(1,s.trips) i;
DO $$ DECLARE first_row integer:=1;last_row integer;total integer; BEGIN
    SELECT trips INTO total FROM seed_settings;
    WHILE first_row<=total LOOP
        last_row:=least(total,first_row+999);
        INSERT INTO public.bookings(user_id,car_vin,created_at,expires_at,status,closed_at)
        SELECT user_id,vin,started-interval '2 minutes',started+interval '13 minutes','used',started
        FROM seed_events WHERE i BETWEEN first_row AND last_row;
        INSERT INTO public.trips(booking_id,tariff_price_id,started_at,start_latitude,start_longitude,start_fuel_l,
            consumption_l_per_100km,ended_at,end_latitude,end_longitude,finish_zone_id,distance_m,fuel_used_l,total_price_kopecks)
        SELECT b.id,p.id,e.started,c.latitude,c.longitude,20,m.consumption_l_per_100km,
            e.started+e.minutes*interval '1 minute',c.latitude+0.001,c.longitude,z.id,
            public.geo_distance_m(c.latitude::double precision,c.longitude::double precision,(c.latitude+0.001)::double precision,c.longitude::double precision),
            public.calculate_fuel_used(public.geo_distance_m(c.latitude::double precision,c.longitude::double precision,(c.latitude+0.001)::double precision,c.longitude::double precision),m.consumption_l_per_100km),
            public.calculate_trip_price(e.started,e.started+e.minutes*interval '1 minute',p.price_per_minute_kopecks,p.billing_rule)
        FROM seed_events e JOIN public.bookings b ON b.car_vin=e.vin AND b.created_at=e.started-interval '2 minutes'
        JOIN public.cars c ON c.vin=e.vin JOIN public.car_models m ON m.id=c.model_id
        JOIN public.tariff_prices p ON p.tariff_category_id=c.tariff_category_id AND p.valid_from<=e.started AND (p.valid_to IS NULL OR p.valid_to>e.started)
        JOIN public.finish_zones z ON z.name='Центр' WHERE e.i BETWEEN first_row AND last_row;
        INSERT INTO public.payments(trip_id,paid_at,amount_kopecks)
        SELECT t.id,t.ended_at,t.total_price_kopecks FROM public.trips t JOIN public.bookings b ON b.id=t.booking_id
        JOIN seed_events e ON e.vin=b.car_vin AND b.created_at=e.started-interval '2 minutes'
        WHERE e.i BETWEEN first_row AND last_row;
        SET CONSTRAINTS ALL IMMEDIATE;
        SET CONSTRAINTS ALL DEFERRED;
        first_row:=last_row+1;
    END LOOP;
END; $$;
INSERT INTO public.bookings(user_id,car_vin,created_at,expires_at,status,closed_at)
SELECT user_id,vin,started+interval '20 minutes',started+interval '35 minutes',
    CASE WHEN mod(i,8)=0 THEN 'expired' ELSE 'cancelled' END,
    CASE WHEN mod(i,8)=0 THEN started+interval '35 minutes' ELSE started+interval '22 minutes' END
FROM seed_events WHERE mod(i,4)=0;
SET CONSTRAINTS ALL IMMEDIATE;
`
}
