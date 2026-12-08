# История и аналитика

Во всех отчётах период задаётся как `[from, to)` в UTC, не более 366 дней. По умолчанию — последние 30 календарных дней, включая текущий. `limit=1..100`, `offset=0..1000000`. Аналитические отчёты имеют фиксированную содержательную сортировку; история поддерживает разрешённые поля `sort` и направление `order`.

| № | Назначение и API | SQL и конструкции |
| --- | --- | --- |
| Q01 | `GET /api/v1/available-cars` | `internal/bookings/search_store.go`: JOIN модели/категории/цены, координаты, NOT EXISTS брони и поездки, сортировка расстояния |
| Q02 | `GET /api/v1/history/trips` | `internal/reports/store.go`, `v_trip_details`: многотабличные JOIN, свой user_id, CTE страницы и счётчика |
| Q03 | `GET /api/v1/cars/{vin}/orders` | `v_car_orders`: LEFT JOIN сохраняет отмены и истечения без поездки |
| Q04 | `GET /api/v1/reports/revenue` | `queries/revenue.sql`: GROUP BY день и категория, COUNT/SUM |
| Q05 | `GET /api/v1/reports/ranking` | `queries/ranking.sql`: несколько CTE, LEFT JOIN всего автопарка, RANK; автомобили без выручки остаются |
| Q06 | `GET /api/v1/reports/conversion` | `queries/conversion.sql`: условные COUNT FILTER, GROUP BY, HAVING minimum; когорта по дате бронирования |
| Q07 | `GET /api/v1/reports/clients` | `queries/clients.sql`: LAG внутри клиента, повторные поездки и средний интервал |
| Q08 | `GET /api/v1/reports/dynamics` | `queries/dynamics.sql`: календарь generate_series, нулевые дни, LAG, накопленная SUM с ROWS UNBOUNDED PRECEDING |

`queries/` находится в `internal/reports`. API возвращает bigint-идентификаторы строками, деньги целыми копейками, точные дроби строками. Публичных отчётов нет: Q02 доступен своему клиенту, Q03–Q08 оператору и администратору. Клиент не может передать чужой user_id.

## Колонки аналитических ответов

- `revenue`: day, tariff_category_id, completed_trips, revenue_kopecks.
- `ranking`: rank, vin, registration_number, completed_trips, revenue_kopecks, duration_seconds. Ранг сравнивает выручку и длительность; VIN делает итоговый порядок устойчивым.
- `conversion`: day, bookings, used, cancelled, expired, active, conversion_percent. Минимум бронирований задаётся `minimum`; делитель относится к той же когорте.
- `clients`: user_id, completed_trips, total_kopecks, repeated_visits, average_interval_seconds. LAG вычисляется только между поездками, завершёнными в выбранном периоде.
- `dynamics`: day, completed_trips, used_cars, revenue_kopecks, previous_revenue, change_kopecks, change_percent, cumulative_kopecks. Рост относительно нулевой базы — NULL, а не бесконечность.
- `snapshot`: day, car_vin, tariff_category_id, completed_trips, revenue_kopecks, duration_seconds, distance_m; верхний уровень содержит refreshed_at.

## Представления и обновление

Миграция 010 создаёт два VIEW и `mv_daily_car_stats` с уникальным индексом `(day, car_vin, tariff_category_id)`. Сводка хранит завершённые поездки по суткам UTC. Поэтому `snapshot` принимает только полуночные границы UTC.

`POST /api/v1/admin/reports/refresh`, JSON `{}`, доступен администратору. SECURITY DEFINER-функция с закреплённым search_path выполняет `REFRESH MATERIALIZED VIEW CONCURRENTLY` и обновляет отметку времени в одной транзакции. Transaction advisory lock исключает одновременные обновления. Данные сводки и refreshed_at читаются одним SQL-запросом. Нужное для обновления право TEMP имеет владелец схемы, прикладная роль его не получает.

До обновления сводка может отставать от текущих поездок; интерфейс показывает время обновления. Пустая сводка после первоначального создания — допустимое состояние.

## Контрольные ответы

Профиль `control`, период `2026-11-01T00:00:00Z` — `2026-11-03T00:00:00Z`:

| Проверка | Ожидается |
| --- | --- |
| Q04 | 2 строки, всего 7500 копеек |
| Q05 | 3 машины, первая XTA00000000000001 с 6500 коп.; третья без поездок |
| Q06 | 6 броней: 4 used, 1 cancelled, 1 expired |
| Q08 с добавлением 3 ноября | Нулевой день сохранён, накопленная выручка 7500 |

Автоматические проверки: `scripts/analytics_checks.sql` и `RUN_REPORT_TESTS=1 go test ./internal/reports`. Последняя команда требует загруженного контрольного профиля. SQL-проверки фактически выполнены на PostgreSQL 18.6; сетевой тест Go в текущей среде не выполнен.
