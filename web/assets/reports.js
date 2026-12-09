import { request, query } from './api.js';
import { el, heading, form, button, table, pager, date, money, badge, details, notify } from './ui.js';

const names = [
  ['revenue', 'Выручка по дням'], ['ranking', 'Рейтинг автомобилей'], ['conversion', 'Конверсия бронирований'],
  ['clients', 'Активность клиентов'], ['dynamics', 'Динамика выручки'], ['snapshot', 'Сводка из сохранённого отчёта'],
];
const labels = { rank: 'Место', registration_number: 'Госномер', bookings: 'Бронирования', used: 'С поездкой', cancelled: 'Отмены', expired: 'Истекли', active: 'Действуют', total_kopecks: 'Всего оплачено', repeated_visits: 'Повторные поездки', average_interval_seconds: 'Средний интервал, с', previous_revenue: 'Предыдущий день, коп.', cumulative_kopecks: 'Накопленная выручка', change_percent: 'Изменение, %', used_cars: 'Автомобили', day: 'День UTC', category_name: 'Категория', car_vin: 'Автомобиль', vin: 'VIN',
  completed_trips: 'Поездки', total_bookings: 'Бронирования', used_bookings: 'С поездкой',
  cancelled_bookings: 'Отмены', expired_bookings: 'Истекли', conversion_percent: 'Конверсия, %',
  revenue_kopecks: 'Выручка', total_revenue_kopecks: 'Выручка', cumulative_revenue_kopecks: 'Накопленная выручка',
  change_kopecks: 'Изменение', revenue_rank: 'Место', user_id: 'Клиент ID', email: 'Email',
  average_gap_seconds: 'Интервал, с', distance_m: 'Путь, м', duration_seconds: 'Время, с',
  first_name: 'Имя', last_name: 'Фамилия', tariff_category_id: 'Категория ID',
  total_distance_m: 'Путь, м', total_duration_seconds: 'Время, с', conversion_pct: 'Конверсия, %',
  previous_revenue_kopecks: 'Предыдущий день', difference_kopecks: 'Изменение' };

function dateFields() {
  const until = new Date(); until.setUTCDate(until.getUTCDate() + 1);
  const since = new Date(until); since.setUTCDate(since.getUTCDate() - 30);
  return [{ name: 'from', label: 'С (UTC)', type: 'date', required: true, default: since.toISOString().slice(0, 10) },
    { name: 'to', label: 'До, не включая (UTC)', type: 'date', required: true, default: until.toISOString().slice(0, 10) }];
}
function range(input) {
  return { ...input, from: input.from + 'T00:00:00Z', to: input.to + 'T00:00:00Z' };
}
function reportColumns(items) {
  if (!items.length) return [];
  return Object.keys(items[0]).map(key => ({ key, label: labels[key] || key,
    render: row => key.endsWith('_kopecks') ? money(row[key]) : key === 'day' ? String(row[key]).slice(0, 10) : row[key] ?? '—' }));
}

export async function renderReports(root, user) {
  const fields = [{ name: 'report', label: 'Отчёт', options: names.map(([value, label]) => ({ value, label })) }, ...dateFields(),
    { name: 'minimum', label: 'Минимум бронирований (конверсия)', type: 'number', number: true, min: 0, default: 0 }];
  let filter = { report: 'revenue', ...Object.fromEntries(fields.filter(f => f.default !== undefined).map(f => [f.name, f.default])) };
  const body = el('div');
  async function load(offset = 0) {
    const { report, ...parameters } = range(filter);
    const result = await request('/reports/' + report + query({ ...parameters, limit: 20, offset }));
    body.replaceChildren(result.refreshed_at ? el('p', { class: 'muted' }, 'Снимок обновлён: ' + date(result.refreshed_at)) : null,
      table(reportColumns(result.items), result.items), pager(result, load));
  }
  root.append(heading('Аналитика', 'Итоги поездок, использование автопарка и выручка.', user.role === 'admin' ? button('Обновить сводку', async () => {
    const result = await request('/admin/reports/refresh', { method: 'POST', body: {} });
    notify('Сохранённый отчёт обновлён'); await load();
  }, 'button secondary') : null), el('section', { class: 'panel' }, form(fields, filter, async input => { filter = input; await load(); }, 'Показать')), body);
  await load();
}

export async function renderCarHistory(root) {
  let filter = null;
  const body = el('div');
  async function load(offset = 0) {
    const { vin, ...parameters } = range(filter);
    const result = await request('/cars/' + encodeURIComponent(vin.trim().toUpperCase()) + '/orders' + query({ ...parameters, limit: 20, offset, order: 'desc' }));
    body.replaceChildren(table([{ key: 'id', label: 'Бронь' }, { key: 'user_id', label: 'Клиент ID' },
      { label: 'Создана', render: row => date(row.created_at) }, { label: 'Статус брони', render: row => badge(row.booking_status) },
      { label: 'Статус поездки', render: row => !row.trip_id ? 'Не начата' : row.ended_at ? 'Завершена' : 'В поездке' }, { label: 'Стоимость', render: row => money(row.total_price_kopecks) },
      { label: 'Платёж', render: row => money(row.amount_kopecks) }], result.items), pager(result, load));
  }
  root.append(heading('История автомобиля', 'Все бронирования, включая отменённые и истёкшие.'),
    el('section', { class: 'panel' }, form([{ name: 'vin', label: 'VIN автомобиля', required: true }, ...dateFields()], {}, async input => {
      filter = input; await load();
    }, 'Найти')), body);
}

export async function renderAudit(root) {
  const fields = [...dateFields(), { name: 'entity_type', label: 'Сущность', options: [{ value: '', label: 'Все' },
    ...['cars', 'bookings', 'trips', 'tariff_prices'].map(value => ({ value, label: value }))] }];
  let filter = Object.fromEntries(fields.filter(f => f.default).map(f => [f.name, f.default]));
  const body = el('div');
  async function load(offset = 0) {
    const result = await request('/admin/audit' + query({ ...range(filter), limit: 20, offset, order: 'desc' }));
    body.replaceChildren(table([{ label: 'Время', render: row => date(row.changed_at) }, { key: 'entity_type', label: 'Сущность' },
      { key: 'entity_key', label: 'Ключ' }, { label: 'Операция', render: row => badge(row.operation) }, { key: 'actor_user_id', label: 'Автор ID' },
      { label: 'До / после', render: details }], result.items), pager(result, load));
  }
  root.append(heading('Журнал изменений', 'Изменения фиксируются триггерами в той же транзакции.'),
    el('section', { class: 'panel' }, form(fields, filter, async input => { filter = input; await load(); }, 'Показать')), body);
  await load();
}
