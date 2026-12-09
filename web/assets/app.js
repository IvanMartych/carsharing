import { request, setUserScope, clearCommands } from './api.js';
import { el, heading, form, button, notify, showError, loading, labels } from './ui.js';
import { renderCars, renderRental, renderHistory } from './client.js';
import { renderCatalog } from './catalog.js';
import { renderReports, renderCarHistory, renderAudit } from './reports.js';

const view = document.querySelector('#view');
const navigation = document.querySelector('#navigation');
const account = document.querySelector('#account');
let user = null;
let generation = 0;

const profileFields = [
  { name: 'first_name', label: 'Имя', required: true },
  { name: 'last_name', label: 'Фамилия', required: true },
  { name: 'phone', label: 'Телефон', type: 'tel', nullable: true },
];
const credentials = [
  { name: 'email', label: 'Электронная почта', type: 'email', required: true, autocomplete: 'username' },
  { name: 'password', label: 'Пароль', type: 'password', required: true, minlength: 12, autocomplete: 'current-password' },
];

function authentication(register = false) {
  navigation.hidden = true;
  account.replaceChildren();
  const fields = register
    ? [...profileFields, ...credentials, { name: 'driver_license_number', label: 'Номер водительского удостоверения', required: true }]
    : credentials;
  const submit = form(fields, {}, async input => {
    if (register) await request('/auth/register', { method: 'POST', body: input });
    const session = await request('/auth/login', {
      method: 'POST', body: { email: input.email, password: input.password },
    });
    user = session.user;
    setUserScope(user.id);
    location.hash = user.role === 'client' ? '#cars' : '#fleet';
    await render();
  }, register ? 'Создать аккаунт' : 'Войти');
  view.replaceChildren(el('div', { class: 'welcome' },
    el('div', { class: 'welcome-copy' }, el('p', { class: 'eyebrow' }, 'Город в вашем ритме'),
      el('h1', {}, 'Машина рядом.\nПланы — ваши.'),
      el('p', {}, 'Выберите автомобиль, забронируйте его и отправляйтесь по своим делам.'),
      el('div', { class: 'welcome-art' }, document.querySelector('#car-art').content.cloneNode(true)),
      el('div', { class: 'steps' }, el('span', {}, '01  Выбрать'), el('span', {}, '02  Поехать'), el('span', {}, '03  Завершить'))),
    el('section', { class: 'auth-panel panel' }, el('p', { class: 'eyebrow' }, 'Добро пожаловать'),
      el('h2', {}, register ? 'Новый аккаунт' : 'Вход в кабинет'), submit,
      button(register ? 'Уже есть аккаунт? Войти' : 'Впервые здесь? Зарегистрироваться',
        () => authentication(!register), 'text-button'))));
}

function tabs() {
  if (user.role === 'client') return [['cars', 'Автомобили'], ['rental', 'Моя поездка'], ['history', 'История'], ['profile', 'Профиль']];
  const result = [['fleet', 'Автопарк'], ['models', 'Модели'], ['categories', 'Категории'],
    ['zones', 'Зоны завершения'], ['car-history', 'История автомобиля']];
  if (user.role === 'admin') result.push(['prices', 'Тарифы'], ['reports', 'Аналитика']);
  if (user.role === 'admin') result.push(['staff', 'Сотрудники'], ['clients', 'Клиенты'], ['audit', 'Журнал изменений']);
  return [...result, ['profile', 'Профиль']];
}

async function render() {
  const ticket = ++generation;
  if (!user) return authentication();
  const available = tabs();
  const key = location.hash.slice(1) || available[0][0];
  navigation.hidden = false;
  navigation.replaceChildren(el('p', { class: 'nav-label' }, labels[user.role]),
    ...available.map(([id, label]) => el('a', { href: '#' + id, class: 'nav-link' + (id === key ? ' selected' : '') }, label)));
  const firstName = user.first_name || user.email || 'Пользователь';
  account.replaceChildren(el('span', { class: 'avatar' }, firstName.slice(0, 1)),
    el('span', { class: 'account-name' }, firstName), button('Выйти', async () => {
      await request('/auth/logout', { method: 'POST', body: {} });
      clearCommands(); user = null; await render();
    }, 'text-button'));
  view.replaceChildren(loading());
  const content = el('div');
  try {
    if (!available.some(([id]) => id === key)) throw new Error('Раздел недоступен для вашей роли');
    if (key === 'profile') content.append(heading('Профиль', user.email),
      el('section', { class: 'panel narrow' }, form(profileFields, user, async input => {
        user = await request('/me', { method: 'PUT', body: input });
        notify('Профиль сохранён'); await render();
      })));
    else if (key === 'cars') await renderCars(content, () => { location.hash = '#rental'; });
    else if (key === 'rental') await renderRental(content);
    else if (key === 'history') await renderHistory(content);
    else if (key === 'reports') await renderReports(content, user);
    else if (key === 'car-history') await renderCarHistory(content);
    else if (key === 'audit') await renderAudit(content);
    else await renderCatalog(content, key, user);
    if (ticket === generation) view.replaceChildren(content);
  } catch (error) {
    if (ticket === generation) view.replaceChildren(heading('Не удалось открыть раздел', error.message), button('Повторить', render));
  }
}

async function renderSafely() {
  try { await render(); }
  catch (error) {
    view.replaceChildren(heading('Не удалось загрузить кабинет', error.message || 'Обновите страницу и попробуйте ещё раз.'), button('Повторить', renderSafely));
  }
}

window.addEventListener('hashchange', renderSafely);
window.addEventListener('session-expired', () => {
  if (user) { user = null; clearCommands(); authentication(); notify('Войдите в аккаунт снова', 'error'); }
});
try {
  user = await request('/me');
  setUserScope(user.id);
} catch (error) {
  if (error.status !== 401) showError(error);
}
await renderSafely();
