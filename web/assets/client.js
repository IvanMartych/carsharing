import { request, command, query } from './api.js';
import { el, heading, form, button, money, date, badge, empty, notify, table, pager, carArt, section, loading } from './ui.js';

const coordinates = [
  { name: 'latitude', label: 'Широта', type: 'number', number: true, step: '0.000001', min: -90, max: 90, required: true, default: 55.7558 },
  { name: 'longitude', label: 'Долгота', type: 'number', number: true, step: '0.000001', min: -180, max: 180, required: true, default: 37.6173 },
];

function rublesToKopecks(value) {
  const match = /^(\d+)(?:[.,](\d{1,2}))?$/.exec(String(value).trim());
  if (!match) return '';
  return String(BigInt(match[1]) * 100n + BigInt((match[2] || '').padEnd(2, '0') || '0'));
}

function elapsedText(seconds) {
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const rest = seconds % 60;
  return hours ? `${hours} ч ${minutes} мин ${rest} сек` : `${minutes} мин ${rest} сек`;
}

export async function renderCars(root, onBooked) {
  root.append(heading('Куда поедем?', 'Свободные автомобили с действующим тарифом рядом с вами.'));
  const categories = await request('/tariff-categories?limit=100');
  const fields = [...coordinates,
    { name: 'radius_m', label: 'Радиус, м', type: 'number', min: 1, max: 100000, default: '10000', required: true },
    { name: 'tariff_category_id', label: 'Категория', options: [{ value: '', label: 'Все категории' }, ...categories.items.map(c => ({ value: c.id, label: c.name }))] },
    { name: 'transmission', label: 'Коробка', options: [{ value: '', label: 'Любая' }, { value: 'automatic', label: 'Автомат' }, { value: 'manual', label: 'Механика' }] },
    { name: 'max_price_rubles', label: 'До, ₽/мин', type: 'number', min: 0, max: 10000, step: '0.01' },
  ];
  const list = el('div');
  let filter = { latitude: 55.7558, longitude: 37.6173, radius_m: '10000' };
  async function load(offset = 0) {
    list.replaceChildren(loading());
    const filters = { ...filter };
    if (filters.max_price_rubles !== undefined && filters.max_price_rubles !== '') {
      filters.max_price_kopecks = rublesToKopecks(filters.max_price_rubles);
      delete filters.max_price_rubles;
    }
    const result = await request('/available-cars' + query({ ...filters, limit: 12, offset }));
    list.replaceChildren(el('p', { class: 'result-count' }, 'Доступно: ' + result.total),
      result.items.length ? el('div', { class: 'car-grid' }, result.items.map(car =>
        el('article', { class: 'car-card' }, el('div', { class: 'car-card-top' }, badge(car.category_name), el('span', { class: 'muted' }, Math.round(Number(car.distance_m)) + ' м')),
          el('div', { class: 'car-illustration' }, carArt()), el('h2', {}, car.brand + ' ' + car.model_name),
          el('p', { class: 'muted' }, car.registration_number + ' · ' + (car.transmission === 'automatic' ? 'Автомат' : 'Механика') + ' · ' + car.seats + ' мест'),
          el('p', { class: 'muted' }, 'Топливо: ' + car.fuel_l + ' л'),
          el('div', { class: 'car-card-bottom' }, el('strong', { class: 'price' }, money(car.price_per_minute_kopecks), el('small', {}, ' / мин')),
            button('Забронировать', async () => {
              await command('/bookings', { car_vin: car.vin });
              notify('Автомобиль забронирован'); onBooked();
            }))))) : empty('Поблизости нет свободных машин', 'Попробуйте увеличить радиус или изменить фильтры.'),
      pager(result, load));
  }
  root.append(el('section', { class: 'panel search-panel' }, form(fields, filter, async input => { filter = input; await load(); }, 'Найти автомобиль')), list);
  await load();
}

export async function renderRental(root) {
  root.replaceChildren(heading('Моя поездка', 'Управляйте бронированием и завершением аренды.'));
  const [currentTrip, currentBooking, zones] = await Promise.all([
    request('/trips/current'), request('/bookings/current'), request('/finish-zones?limit=100'),
  ]);
  const trip = currentTrip.trip;
  const booking = currentBooking.booking;
  if (trip) {
    const currentCost = el('strong', { class: 'metric' });
    const elapsed = el('p', { class: 'muted' });
    const difference = new Date(currentTrip.server_time).getTime() - Date.now();
    const updateMeter = () => {
      const seconds = Math.max(0, Math.floor((Date.now() + difference - new Date(trip.started_at).getTime()) / 1000));
      const billableMinutes = Math.max(1, Math.ceil(seconds / 60));
      currentCost.textContent = money(BigInt(trip.price_per_minute_kopecks) * BigInt(billableMinutes));
      elapsed.textContent = 'Длительность: ' + elapsedText(seconds);
    };
    const meter = setInterval(() => { if (!currentCost.isConnected) clearInterval(meter); else updateMeter(); }, 1000);
    updateMeter();
    const panel = section('Вы в пути', el('p', { class: 'eyebrow' }, `${trip.car_brand} ${trip.car_model_name} · ${trip.registration_number}`),
      currentCost, el('p', { class: 'muted' }, money(trip.price_per_minute_kopecks) + ' за минуту'), elapsed,
      el('p', { class: 'muted' }, 'Начало поездки: ' + date(trip.started_at)),
      el('p', {}, 'Текущая сумма обновляется автоматически; итоговый расчёт округляется до полной минуты.'));
    const zoneOptions = zones.items.filter(z => z.is_active);
    const initial = { latitude: trip.start_latitude, longitude: trip.start_longitude };
    const finishForm = form(coordinates, initial, async input => {
      const result = await command('/trips/' + trip.id + '/finish', input);
      const completed = result.trip || result;
      notify('Поездка завершена. Учебный платёж: ' + money(completed.total_price_kopecks));
      await renderRental(root);
    }, 'Завершить и оплатить');
    panel.append(el('h3', {}, 'Место завершения'), el('p', { class: 'muted' }, 'Укажите текущие координаты автомобиля внутри действующей зоны.'),
      el('div', { class: 'button-row' }, zoneOptions.map(zone => button(zone.name, () => {
        finishForm.elements.latitude.value = zone.center_latitude;
        finishForm.elements.longitude.value = zone.center_longitude;
      }, 'button secondary small'))), finishForm);
    root.append(panel);
  } else if (booking) {
    const remaining = el('strong', { class: 'metric' });
    const start = button('Начать поездку', async () => {
      await command('/bookings/' + booking.id + '/start', {}); await renderRental(root);
    });
    const difference = new Date(currentBooking.server_time).getTime() - Date.now();
    const update = () => {
      const seconds = Math.max(0, Math.ceil((new Date(booking.expires_at).getTime() - Date.now() - difference) / 1000));
      remaining.textContent = Math.floor(seconds / 60) + ':' + String(seconds % 60).padStart(2, '0');
      start.disabled = seconds === 0;
    };
    const timer = setInterval(() => { if (!remaining.isConnected) clearInterval(timer); else update(); }, 1000);
    update();
    root.append(section('Автомобиль ждёт вас', el('p', {}, booking.car_vin), remaining,
      el('p', { class: 'muted' }, 'Бронирование до ' + date(booking.expires_at)),
      el('div', { class: 'button-row' }, start, button('Отменить бронь', async () => {
        await command('/bookings/' + booking.id + '/cancel', {}); await renderRental(root);
      }, 'button secondary')), button('Обновить состояние', () => renderRental(root), 'text-button')));
  } else root.append(empty('Сейчас нет активной поездки', 'Выберите свободную машину в разделе «Автомобили».'),
    el('a', { class: 'button', href: '#cars' }, 'Выбрать автомобиль'));
}

export async function renderHistory(root, offset = 0, filter = null) {
  if (!filter) {
    const until = new Date();
    until.setUTCDate(until.getUTCDate() + 1);
    const since = new Date(until);
    since.setUTCDate(since.getUTCDate() - 30);
    filter = { from: since.toISOString().slice(0, 10), to: until.toISOString().slice(0, 10), q: '' };
  }
  const result = await request('/history/trips' + query({
    from: filter.from + 'T00:00:00Z', to: filter.to + 'T00:00:00Z', q: filter.q,
    limit: 20, offset, order: 'desc',
  }));
  const fields = [
    { name: 'from', label: 'С (UTC)', type: 'date', required: true },
    { name: 'to', label: 'До, не включая (UTC)', type: 'date', required: true },
    { name: 'q', label: 'Поиск по машине', placeholder: 'Номер, марка или модель' },
  ];
  root.replaceChildren(heading('История поездок', 'Завершённые поездки и учебные платежи за выбранный период.'),
    el('section', { class: 'panel' }, form(fields, filter, input => renderHistory(root, 0, input), 'Показать')), table([
    { label: 'Автомобиль', render: row => `${row.car_brand} ${row.car_model_name} · ${row.registration_number}` }, { label: 'Начало', render: row => date(row.started_at) },
    { label: 'Завершение', render: row => date(row.ended_at) }, { key: 'billable_minutes', label: 'Минуты' },
    { label: 'Стоимость', render: row => money(row.total_price_kopecks) },
    { label: 'Оплачено', render: row => money(row.amount_kopecks) },
  ], result.items), pager(result, next => renderHistory(root, next, filter)));
}
