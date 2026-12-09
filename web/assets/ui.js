export function el(tag, attributes = {}, ...children) {
    const node = document.createElement(tag);
    for (const [key, value] of Object.entries(attributes)) {
        if (value === undefined || value === null)
            continue;
        if (key === 'class')
            node.className = value;
        else if (key === 'text')
            node.textContent = value;
        else if (key === 'on')
            for (const [event, handler] of Object.entries(value))
                node.addEventListener(event, handler);
        else if (key === 'value')
            node.value = value;
        else if (key === 'checked')
            node.checked = value;
        else if (key === 'disabled')
            node.disabled = value;
        else
            node.setAttribute(key, String(value));
    }
    for (const child of children.flat(Infinity)) {
        if (child !== null && child !== undefined)
            node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    }
    return node;
}
export function money(value) {
    if (value === null || value === undefined) return '—';
    if (typeof value === 'number' && !Number.isSafeInteger(value)) return 'Сумма вне диапазона';
    try {
        const amount = BigInt(String(value));
        const absolute = amount < 0n ? -amount : amount;
        return (amount < 0n ? '−' : '') + new Intl.NumberFormat('ru-RU').format(absolute / 100n)
            + ',' + (absolute % 100n).toString().padStart(2, '0') + ' ₽';
    } catch {
        return '—';
    }
}
export const date = value => value ? new Intl.DateTimeFormat('ru-RU', { dateStyle: 'short', timeStyle: 'short' }).format(new Date(value)) : '—';
export const labels = { client: 'Клиент', operator: 'Оператор', admin: 'Администратор', active: 'Действует', used: 'Бронь использована', cancelled: 'Отменена', expired: 'Истекла', in_service: 'В эксплуатации', maintenance: 'Обслуживание', retired: 'Архив', automatic: 'Автомат', manual: 'Механика', INSERT: 'Создание', UPDATE: 'Изменение', DELETE: 'Удаление' };
export function badge(value) { return el('span', { class: 'badge badge-' + value }, labels[value] || value); }
export function heading(title, subtitle, action) { return el('div', { class: 'page-heading' }, el('div', {}, el('p', { class: 'eyebrow' }, 'Личный кабинет'), el('h1', {}, title), subtitle && el('p', { class: 'muted' }, subtitle)), action); }
export function empty(title = 'Здесь пока пусто', detail = 'Новые записи появятся после первого действия.') { return el('div', { class: 'empty' }, el('span', { class: 'empty-symbol' }, '○'), el('h3', {}, title), el('p', { class: 'muted' }, detail)); }
export function loading() { return el('div', { class: 'loading' }, 'Загрузка…'); }
export function notify(message, type = 'success') { const box = el('div', { class: 'notice ' + type, role: 'status' }, message, el('button', { class: 'notice-close', 'aria-label': 'Закрыть', on: { click: () => box.remove() } }, '×')); document.querySelector('#notices').append(box); if (type === 'success')
    setTimeout(() => box.remove(), 7000); }
export function showError(error) { notify(error.message || 'Не удалось выполнить действие', 'error'); }
export function button(text, action, className = 'button') { const node = el('button', { class: className, type: 'button', on: { click: async () => { node.disabled = true; try {
            await action();
        }
        catch (error) {
            showError(error);
        }
        finally {
            node.disabled = false;
        } } } }, text); return node; }
export function table(columns, rows) { if (!rows.length)
    return empty(); return el('div', { class: 'table-wrap' }, el('table', {}, el('thead', {}, el('tr', {}, columns.map(column => el('th', {}, column.label)))), el('tbody', {}, rows.map(row => el('tr', {}, columns.map(column => el('td', {}, column.render ? column.render(row) : row[column.key] ?? '—'))))))); }
export function pager(result, change) { const node = el('div', { class: 'pager' }, el('span', { class: 'muted' }, result.total ? 'Записи ' + (result.offset + 1) + '–' + Math.min(result.offset + result.limit, result.total) + ' из ' + result.total : 'Нет записей'), el('div', { class: 'button-row' }, button('← Назад', () => change(Math.max(0, result.offset - result.limit)), 'button secondary'), button('Далее →', () => change(result.offset + result.limit), 'button secondary'))); const buttons = node.querySelectorAll('button'); buttons[0].disabled = result.offset === 0; buttons[1].disabled = result.offset + result.limit >= result.total; return node; }
export function field(def, value) {
    const label = el('label', { class: 'field', 'data-field': def.name }, el('span', {}, def.label));
    let input;
    if (def.options) {
        input = el('select', { name: def.name, required: def.required || null }, def.options.map(option => el('option', { value: option.value }, option.label)));
        input.value = value ?? def.default ?? def.options[0]?.value ?? '';
    }
    else if (def.type === 'checkbox') {
        input = el('input', { type: 'checkbox', name: def.name, checked: value ?? def.default ?? false });
        label.classList.add('checkbox');
    }
    else {
        input = el('input', { name: def.name, type: def.type || 'text', value: value ?? def.default ?? '', required: def.required || null, placeholder: def.placeholder || '', step: def.step || null, min: def.min ?? null, max: def.max ?? null, minlength: def.minlength || null, autocomplete: def.autocomplete || 'off', inputmode: def.inputmode || null });
    }
    label.append(input);
    if (def.help)
        label.append(el('small', { class: 'muted' }, def.help));
    label.append(el('small', { class: 'field-error', hidden: true, 'data-error-for': def.name, role: 'alert' }));
    return label;
}
export function values(form, definitions) { const result = {}; for (const def of definitions) {
    const input = form.elements.namedItem(def.name);
    let value = def.type === 'checkbox' ? input.checked : input.value.trim();
    if (def.type === 'password')
        value = input.value;
    if (def.number && value !== '')
        value = Number(value);
    if (def.datetime)
        value = value ? new Date(value).toISOString() : null;
    if (def.nullable && value === '')
        value = null;
    result[def.name] = value;
} return result; }
function fieldValidationMessage(name, label) {
    const messages = {
        first_name: 'Укажите имя длиной от 1 до 80 символов.', last_name: 'Укажите фамилию длиной от 1 до 80 символов.',
        phone: 'Оставьте поле пустым или укажите телефон с + и 10–15 цифрами.',
        email: 'Укажите корректный адрес электронной почты; он должен быть уникальным.',
        password: 'Пароль должен содержать от 12 до 128 символов.',
        driver_license_number: 'Укажите номер водительского удостоверения.',
        vin: 'Укажите уникальный VIN из 17 допустимых символов.',
        registration_number: 'Укажите уникальный госномер длиной не более 16 символов.',
        model_id: 'Выберите существующую модель автомобиля.', tariff_category_id: 'Выберите существующую тарифную категорию.',
        status: 'Выберите одно из доступных состояний.', fuel_l: 'Топливо должно быть от 0 до объёма бака выбранной модели.',
        latitude: 'Широта должна быть числом от −90 до 90.', longitude: 'Долгота должна быть числом от −180 до 180.',
        maintenance_note: 'Заметка не должна превышать допустимую длину.',
        brand: 'Укажите марку длиной от 1 до 80 символов.', model_name: 'Укажите модель длиной от 1 до 80 символов.',
        model_year: 'Укажите год выпуска от 1886 до 2100.', transmission: 'Выберите тип коробки передач.', seats: 'Количество мест должно быть от 1 до 9.',
        tank_capacity_l: 'Объём бака должен быть больше 0 и не превышать 200 л.', consumption_l_per_100km: 'Расход должен быть больше 0.',
        price_per_minute_kopecks: 'Цена должна быть от 1 до 1 000 000 копеек за минуту.', billing_rule: 'Выберите поддерживаемое правило округления.',
        valid_from: 'Дата начала должна быть будущей и позже предыдущего тарифа.',
        name: 'Укажите название длиной от 1 до 120 символов.', description: 'Описание превышает допустимую длину.',
        center_latitude: 'Широта центра должна быть числом от −90 до 90.', center_longitude: 'Долгота центра должна быть числом от −180 до 180.',
        radius_m: 'Радиус должен быть положительным числом.', is_active: 'Укажите доступность записи.',
        unavailable_until: 'Укажите корректную дату и время либо оставьте поле пустым.', from: 'Укажите корректный период дат.', to: 'Дата окончания должна быть позже даты начала.',
        entity_type: 'Выберите допустимую сущность.', operation: 'Выберите допустимый тип изменения.',
    };
    return messages[name] || `Проверьте значение поля «${label}»: формат или допустимое значение не подходит.`;
}

export function form(definitions, initial, onSubmit, submit = 'Сохранить') {
    const node = el('form', { class: 'form-grid' }, definitions.map(def => field(def, initial[def.name])));
    const submitButton = el('button', { class: 'button', type: 'submit' }, submit);
    const errorBox = el('p', { class: 'form-error', 'aria-live': 'polite' });
    node.append(el('div', { class: 'form-actions' }, errorBox, submitButton));
    node.addEventListener('input', event => {
        const input = event.target;
        if (input.name) { input.removeAttribute('aria-invalid'); const message = node.querySelector(`[data-error-for="${CSS.escape(input.name)}"]`); if (message) { message.textContent = ''; message.hidden = true; } }
    });
    node.addEventListener('change', event => {
        const input = event.target;
        if (input.name) { input.removeAttribute('aria-invalid'); const message = node.querySelector(`[data-error-for="${CSS.escape(input.name)}"]`); if (message) { message.textContent = ''; message.hidden = true; } }
    });
    node.addEventListener('submit', async (event) => { event.preventDefault(); submitButton.disabled = true; errorBox.textContent = ''; try {
        await onSubmit(values(node, definitions), node);
    }
    catch (error) {
        errorBox.textContent = error.message || 'Не удалось сохранить';
        if (error.details?.fields?.length) {
            for (const name of error.details.fields) {
                const input = node.elements.namedItem(name);
                const definition = definitions.find(item => item.name === name);
                const errorText = node.querySelector(`[data-error-for="${CSS.escape(name)}"]`);
                if (!input || !definition || !errorText) continue;
                input.setAttribute('aria-invalid', 'true');
                errorText.textContent = fieldValidationMessage(name, definition.label);
                errorText.hidden = false;
            }
        }
        if (error.details?.errors)
            node.append(el('ul', { class: 'import-errors' }, error.details.errors.map(issue => el('li', {}, 'Строка ' + issue.line + ': ' + issue.message))));
    }
    finally {
        submitButton.disabled = false;
    } });
    return node;
}
export function dialog(title, content) { const node = el('dialog', { class: 'dialog' }, el('div', { class: 'dialog-heading' }, el('h2', {}, title), button('×', () => node.close(), 'icon-button')), content); document.body.append(node); node.addEventListener('close', () => node.remove()); node.showModal(); return node; }
export function details(value) { return button('Подробнее', () => dialog('Содержимое записи', el('pre', { class: 'json-detail' }, JSON.stringify(value, null, 2))), 'button small secondary'); }
export function carArt() { return document.querySelector('#car-art').content.cloneNode(true); }
export function section(title, ...children) { return el('section', { class: 'panel' }, el('h2', {}, title), ...children); }
