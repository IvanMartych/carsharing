import { request, command, query } from './api.js';
import { el, heading, form, button, dialog, notify, table, pager, date, money, badge, field, empty } from './ui.js';

const text = (name, label, extra = {}) => ({ name, label, required: true, ...extra });
const number = (name, label, extra = {}) => text(name, label, { type: 'number', number: true, ...extra });
const decimal = (name, label, extra = {}) => text(name, label, { type: 'number', step: '0.001', ...extra });
const active = { name: 'is_active', label: 'Доступен', type: 'checkbox', default: true };
const choices = values => values.map(([value, label]) => ({ value, label }));
const select = (name, label, options) => text(name, label, { options });
const profile = [text('first_name', 'Имя'), text('last_name', 'Фамилия'),
  { name: 'phone', label: 'Телефон', type: 'tel', nullable: true }];
const column = (key, label) => ({ key, label });

function configuration(key, lookups) {
  const category = select('tariff_category_id', 'Категория', lookups.categories);
  const model = select('model_id', 'Модель', lookups.models);
  const coordinates = [number('latitude', 'Широта', { step: '0.000001', min: -90, max: 90 }),
    number('longitude', 'Долгота', { step: '0.000001', min: -180, max: 180 })];
  const datetime = (name, label, required = true) => text(name, label, { type: 'datetime-local', datetime: true, required, nullable: !required });
  const configs = {
    fleet: { title: 'Автопарк', endpoint: '/cars', writer: 'operator', identity: 'vin',
      fields: [text('vin', 'VIN', { createOnly: true }), { ...model, createOnly: true }, text('registration_number', 'Госномер'), category,
        select('status', 'Состояние', choices([['in_service', 'В эксплуатации'], ['maintenance', 'Обслуживание'], ['retired', 'Архив']])),
        decimal('fuel_l', 'Топливо, л', { min: 0, max: 200 }), ...coordinates,
        datetime('unavailable_until', 'Недоступен до', false), { name: 'maintenance_note', label: 'Заметка об обслуживании', nullable: true }],
      columns: [column('vin', 'VIN'), column('registration_number', 'Госномер'), { label: 'Состояние', render: row => row.unavailable_until && new Date(row.unavailable_until) > new Date() ? badge('maintenance') : badge(row.status) },
        column('fuel_l', 'Топливо, л'), { label: 'Недоступен до', render: row => date(row.unavailable_until) }] },
    models: { title: 'Модели автомобилей', endpoint: '/car-models', writer: 'operator',
      fields: [text('brand', 'Марка'), text('model_name', 'Модель'), number('model_year', 'Год', { min: 1886, max: 2100 }),
        select('transmission', 'Коробка', choices([['automatic', 'Автомат'], ['manual', 'Механика']])), number('seats', 'Мест', { min: 1, max: 9 }),
        decimal('tank_capacity_l', 'Объём бака, л', { min: 1, max: 200 }), decimal('consumption_l_per_100km', 'Расход, л/100 км', { min: 0.001 })],
      columns: [column('brand', 'Марка'), column('model_name', 'Модель'), column('model_year', 'Год'), column('seats', 'Мест'), column('tank_capacity_l', 'Бак, л')] },
    categories: { title: 'Тарифные категории', endpoint: '/tariff-categories', writer: 'admin',
      fields: [text('name', 'Название'), { name: 'description', label: 'Описание', nullable: true }, active],
      columns: [column('name', 'Название'), column('description', 'Описание'), { label: 'Доступна', render: row => row.is_active ? 'Да' : 'Нет' }] },
    prices: { title: 'История тарифов', endpoint: '/tariff-prices', writer: 'admin',
      fields: [{ ...category, createOnly: true }, number('price_per_minute_kopecks', 'Цена, коп./мин', { min: 1, max: 1000000 }),
        select('billing_rule', 'Округление', choices([['ceil_minute_v1', 'До полной минуты']])), datetime('valid_from', 'Действует с')],
      columns: [column('tariff_category_id', 'Категория ID'), { label: 'Цена / мин', render: row => money(row.price_per_minute_kopecks) },
        { label: 'С', render: row => date(row.valid_from) }, { label: 'До', render: row => date(row.valid_to) }] },
    zones: { title: 'Зоны завершения', endpoint: '/finish-zones', writer: 'admin',
      fields: [text('name', 'Название'), number('center_latitude', 'Широта центра', { step: '0.000001', min: -90, max: 90 }),
        number('center_longitude', 'Долгота центра', { step: '0.000001', min: -180, max: 180 }), decimal('radius_m', 'Радиус, м', { min: 1 }), active],
      columns: [column('name', 'Название'), column('center_latitude', 'Широта'), column('center_longitude', 'Долгота'), column('radius_m', 'Радиус, м'),
        { label: 'Активна', render: row => row.is_active ? 'Да' : 'Нет' }] },
    staff: { title: 'Сотрудники', endpoint: '/admin/staff', writer: 'admin', disable: true,
      fields: [...profile, text('email', 'Email', { type: 'email' }), text('password', 'Пароль', { type: 'password', minlength: 12, createOnly: true }),
        select('role', 'Роль', choices([['operator', 'Оператор'], ['admin', 'Администратор']])), { ...active, editOnly: true }],
      columns: [column('email', 'Email'), column('first_name', 'Имя'), column('last_name', 'Фамилия'), { label: 'Роль', render: row => badge(row.role) },
        { label: 'Активен', render: row => row.is_active ? 'Да' : 'Нет' }] },
    clients: { title: 'Клиенты', endpoint: '/admin/clients', writer: null, clients: true,
      columns: [column('email', 'Email'), column('first_name', 'Имя'), column('last_name', 'Фамилия'), column('driver_license_number', 'Удостоверение'),
        { label: 'Активен', render: row => row.is_active ? 'Да' : 'Нет' }] },
  };
  return configs[key];
}

function localTime(value) {
  if (!value) return '';
  const instant = new Date(value);
  return new Date(instant.getTime() - instant.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}

export async function renderCatalog(root, key, user) {
  const lookups = { categories: [], models: [] };
  if (key === 'fleet' || key === 'prices') {
    const categories = await request('/tariff-categories?limit=100');
    lookups.categories = categories.items.map(row => ({ value: row.id, label: row.name }));
  }
  if (key === 'fleet') {
    const models = await request('/car-models?limit=100');
    lookups.models = models.items.map(row => ({ value: row.id, label: row.brand + ' ' + row.model_name + ' (' + row.model_year + ')' }));
  }
  const config = configuration(key, lookups);
  const writable = user.role === config.writer;
  const body = el('div');
  let search = '';
  let status = '';
  const searchPlaceholder = { fleet: 'VIN или госномер', models: 'Марка или модель', categories: 'Название категории', prices: 'Тарифная категория', zones: 'Название зоны', staff: 'Имя или email', clients: 'Имя или email' }[key] || 'Название или номер';

  function edit(row = null) {
    const definitions = config.fields.filter(def => row ? !def.createOnly : !def.editOnly);
    const initial = { ...(row || {}) };
    for (const def of definitions) if (def.datetime) initial[def.name] = localTime(initial[def.name]);
    const modal = dialog(row ? 'Изменить запись' : 'Новая запись', form(definitions, initial, async input => {
      const path = config.endpoint + (row ? '/' + encodeURIComponent(row[config.identity || 'id']) : '');
      await request(path, { method: row ? 'PUT' : 'POST', body: input });
      modal.close(); notify('Запись сохранена'); await load();
    }));
  }

  function remove(row) {
    const modal = dialog(config.disable ? 'Отключить сотрудника?' : 'Удалить запись?',
      el('div', {}, el('p', {}, config.disable ? 'Сотрудник больше не сможет входить в систему.' : 'Связанные записи могут запрещать удаление. Подтвердите действие.'),
        button('Подтвердить', async () => {
          await request(config.endpoint + '/' + encodeURIComponent(row[config.identity || 'id']), { method: 'DELETE' });
          modal.close(); notify(config.disable ? 'Сотрудник отключён' : 'Запись удалена'); await load();
        }, 'button danger')));
  }

  function refuel(row) {
    const modal = dialog('Заправить ' + row.registration_number, el('div', {},
      el('p', { class: 'muted' }, 'Укажите итоговый уровень топлива. После заправки автомобиль будет недоступен 12 часов.'),
      form([decimal('fuel_l', 'Топливо после заправки, л', { min: 0, max: 200 })], { fuel_l: row.fuel_l }, async input => {
        await command('/cars/' + row.vin + '/refuel', input);
        modal.close(); notify('Заправка зарегистрирована'); await load();
      })));
  }

  function importCSV() {
    const input = el('input', { type: 'file', accept: '.csv,text/csv', required: true });
    const errors = el('div', { class: 'form-error', 'aria-live': 'polite' });
    const modal = dialog('Импорт автомобилей', el('div', {},
      el('p', {}, 'UTF-8 CSV, до 5 МБ и 5000 строк. Весь файл сохраняется одной транзакцией.'),
      el('a', { href: '/assets/cars-example.csv', download: 'cars-example.csv', class: 'text-button' }, 'Скачать пример CSV'), input, errors,
      button('Проверить и загрузить', async () => {
        if (!input.files.length) { errors.textContent = 'Выберите CSV-файл'; return; }
        if (input.files[0].size > 5 * 1024 * 1024) { errors.textContent = 'Размер файла превышает 5 МБ'; return; }
        errors.replaceChildren();
        try {
          const result = await request('/cars/import', { method: 'POST', body: await input.files[0].text(), headers: { 'Content-Type': 'text/csv' } });
          modal.close(); notify('Загружено автомобилей: ' + result.imported); await load();
        } catch (error) {
          errors.append(el('p', {}, error.message), el('ul', {}, (error.details?.errors || []).map(issue => el('li', {}, 'Строка ' + issue.line + ': ' + issue.message))));
        }
      })));
  }

  async function load(offset = 0) {
    const result = await request(config.endpoint + query({ q: key === 'prices' ? '' : search, status: key === 'fleet' ? status : '', limit: 20, offset }));
    const columns = [...config.columns];
    if (writable || config.clients) columns.push({ label: 'Действия', render: row => el('div', { class: 'button-row' },
      ...(config.clients ? [button(row.is_active ? 'Заблокировать' : 'Разблокировать', async () => {
        await request('/admin/clients/' + row.id + '/status', { method: 'PUT', body: { is_active: !row.is_active } }); await load(offset);
      }, 'button small secondary')] : [button('Изменить', () => edit(row), 'button small secondary'),
        button(config.disable ? 'Отключить' : 'Удалить', () => remove(row), 'button small text-button'),
        ...(key === 'fleet' ? [button('Заправить', () => refuel(row), 'button small secondary')] : [])])) });
    body.replaceChildren(table(columns, result.items), pager(result, load));
  }

  root.append(heading(config.title, 'Справочники и операции вашего автопарка.', writable ? button('＋ Добавить', () => edit()) : null),
    el('section', { class: 'panel' }, form([{ name: 'q', label: 'Поиск', placeholder: searchPlaceholder }, ...(key === 'fleet' ? [select('status', 'Состояние', choices([['', 'Все состояния'], ['in_service', 'В эксплуатации'], ['maintenance', 'Обслуживание'], ['retired', 'Архив']]))] : [])], { status }, async input => {
      search = input.q; status = input.status || ''; await load();
    }, 'Найти'), key === 'prices' ? el('p', { class: 'muted' }, 'Поиск по тексту для истории тарифов не применяется. Новая цена начинает действовать в будущем; использованные цены сохраняются.') : null,
    key === 'fleet' && writable ? button('Импорт CSV', importCSV, 'button secondary') : null), body);
  await load();
}
