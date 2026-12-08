// Автономная проверка DOM с фиксированными ответами API. Это не сквозной тест БД.
// node scripts/ui-check.mjs "C:/Program Files/Google/Chrome/Application/chrome.exe"
import { spawn } from 'node:child_process';
import { readFile, writeFile, mkdir } from 'node:fs/promises';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import assert from 'node:assert/strict';

const browserPath = process.argv[2];
if (!browserPath) throw new Error('Передайте путь к Chrome или Edge');
await mkdir('.cache/ui', { recursive: true });
await mkdir('docs/ui', { recursive: true });
let html = await readFile('web/index.html', 'utf8');
html = html.replaceAll('href="/assets/', 'href="' + pathToFileURL(resolve('web/assets')).href + '/')
  .replaceAll('src="/assets/', 'src="' + pathToFileURL(resolve('web/assets')).href + '/');
await writeFile('.cache/ui/index.html', html);
const browser = spawn(browserPath, ['--headless=new', '--disable-gpu', '--no-first-run', '--no-default-browser-check',
  '--disable-extensions', '--disable-background-networking', '--allow-file-access-from-files', '--remote-debugging-pipe',
  '--user-data-dir=' + resolve('.cache/ui/profile')], { windowsHide: true, stdio: ['ignore', 'ignore', 'pipe', 'pipe', 'pipe'] });
const pending = new Map();
let sequence = 0;
let buffer = '';
browser.stdio[4].on('data', chunk => {
  buffer += chunk.toString();
  for (let boundary; (boundary = buffer.indexOf('\0')) !== -1;) {
    const message = JSON.parse(buffer.slice(0, boundary)); buffer = buffer.slice(boundary + 1);
    if (message.id) {
      const callback = pending.get(message.id);
      if (callback) { pending.delete(message.id); message.error ? callback.reject(new Error(JSON.stringify(message.error))) : callback.resolve(message.result); }
    }
  }
});
function send(method, params = {}, sessionId) {
  return new Promise((resolveCall, reject) => {
    const id = ++sequence;
    const timeout = setTimeout(() => { pending.delete(id); reject(new Error('CDP timeout: ' + method)); }, 20000);
    pending.set(id, { resolve: result => { clearTimeout(timeout); resolveCall(result); }, reject: error => { clearTimeout(timeout); reject(error); } });
    browser.stdio[3].write(JSON.stringify({ id, method, params, sessionId }) + '\0');
  });
}

// Фикстуры независимы от PostgreSQL; изменения отражают только состояние экрана.
function fixtures(role) {
  window.__errors = [];
  window.addEventListener('error', event => window.__errors.push(event.message));
  window.addEventListener('unhandledrejection', event => window.__errors.push(String(event.reason)));
  const user = { id: '1', role, first_name: 'Иван', last_name: 'Мартыч', email: 'user@example.test', is_active: true };
  const car = { vin: 'XTA00000000000001', registration_number: 'А123АА77', brand: 'Lada', model_name: 'Vesta', model_year: 2025,
    transmission: 'automatic', seats: 5, tariff_category_id: '1', category_name: 'Эконом', fuel_l: '25.000', latitude: 55.7558, longitude: 37.6173,
    price_per_minute_kopecks: 1000, distance_m: '250.000', status: 'in_service', model_id: '1' };
  const model = { id: '1', brand: 'Lada', model_name: 'Vesta', model_year: 2025, transmission: 'automatic', seats: 5, tank_capacity_l: '50.000', consumption_l_per_100km: '8.000' };
  const zone = { id: '1', name: 'Центр', center_latitude: 55.7558, center_longitude: 37.6173, radius_m: '5000.000', is_active: true };
  let booking = null, trip = null;
  const page = (items, url) => ({ items, total: items.length, limit: Number(url.searchParams.get('limit') || 20), offset: 0 });
  window.fetch = async (path, options = {}) => {
    const url = new URL('https://fixture.test' + path), route = url.pathname.replace('/api/v1', '');
    const method = options.method || 'GET';
    const answer = value => new Response(JSON.stringify(value), { status: 200, headers: { 'Content-Type': 'application/json' } });
    if (route === '/me') return role === 'guest' ? new Response(JSON.stringify({ message: 'Требуется вход' }), { status: 401 }) : answer(user);
    if (route === '/auth/logout') return new Response(null, { status: 204 });
    if (route === '/tariff-categories') return answer(page([{ id: '1', name: 'Эконом', is_active: true }], url));
    if (route === '/car-models') return answer(page([model], url));
    if (route === '/cars') return answer(page([car], url));
    if (route === '/tariff-prices') return answer(page([{ id: '1', tariff_category_id: '1', price_per_minute_kopecks: 1000, billing_rule: 'ceil_minute_v1', valid_from: '2026-01-01T00:00:00Z', valid_to: null }], url));
    if (route === '/finish-zones') return answer(page([zone], url));
    if (route === '/available-cars') return answer(page([car, { ...car, vin: 'XTA00000000000002', brand: 'Kia', model_name: 'Rio', category_name: 'Комфорт', distance_m: '640.000', price_per_minute_kopecks: 1500 }], url));
    if (route === '/bookings/current') return answer({ booking, server_time: new Date().toISOString() });
    if (route === '/trips/current') return answer({ trip, server_time: new Date().toISOString() });
    if (route === '/bookings' && method === 'POST') {
      if (!options.headers['Idempotency-Key']) throw new Error('Нет ключа идемпотентности');
      booking = { id: '10', car_vin: car.vin, status: 'active', expires_at: new Date(Date.now() + 900000).toISOString() };
      return answer(booking);
    }
    if (route === '/bookings/10/start') {
      trip = { id: '20', car_vin: car.vin, price_per_minute_kopecks: 1000, started_at: new Date().toISOString(), start_latitude: 55.7558, start_longitude: 37.6173 };
      booking = null; return answer(trip);
    }
    if (route === '/trips/20/finish') {
      const result = { ...trip, total_price_kopecks: 1000, payment: { amount_kopecks: 1000 } };
      trip = null; return answer(result);
    }
    if (route === '/history/trips') return answer(page([{ id: '20', car_vin: car.vin, started_at: '2026-11-28T10:00:00Z', ended_at: '2026-11-28T10:20:00Z', billable_minutes: 20, total_price_kopecks: 20000, amount_kopecks: 20000 }], url));
    if (route === '/admin/staff' || route === '/admin/clients') return answer(page([user], url));
    if (route === '/admin/audit') return answer(page([], url));
    if (route.startsWith('/reports/')) return answer(page([{ day: '2026-11-28', completed_trips: 32, revenue_kopecks: 125000 }], url));
    throw new Error('Неожиданный запрос: ' + method + ' ' + route);
  };
}

try {
  const { targetId } = await send('Target.createTarget', { url: 'about:blank' });
  const { sessionId } = await send('Target.attachToTarget', { targetId, flatten: true });
  const call = (method, params) => send(method, params, sessionId);
  const evaluate = async expression => {
    const result = await call('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    if (result.exceptionDetails) throw new Error(JSON.stringify(result.exceptionDetails));
    return result.result.value;
  };
  async function waitFor(expression) {
    await evaluate(`new Promise((resolve,reject)=>{const deadline=Date.now()+10000;const check=()=>{if(${expression})resolve(true);else if(Date.now()>deadline)reject(new Error('DOM timeout'));else setTimeout(check,30);};check();})`);
  }
  for (const role of ['guest', 'client', 'operator', 'admin']) {
    const script = await call('Page.addScriptToEvaluateOnNewDocument', { source: '(' + fixtures.toString() + ')(' + JSON.stringify(role) + ')' });
    await call('Emulation.setDeviceMetricsOverride', { width: 1440, height: 1000, deviceScaleFactor: 1, mobile: false });
    await call('Page.navigate', { url: pathToFileURL(resolve('.cache/ui/index.html')).href });
    await waitFor("document.querySelector('h1') && !document.querySelector('.loading')");
    assert.equal(await evaluate("document.body.textContent.includes('Не удалось открыть раздел')"), false);
    const image = await call('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false });
    await writeFile('docs/ui/' + role + '-desktop.png', Buffer.from(image.data, 'base64'));
    if (role === 'client') {
      await evaluate("[...document.querySelectorAll('button')].find(b=>b.textContent==='Забронировать').click()");
      await waitFor("document.body.textContent.includes('Автомобиль ждёт вас')");
      await evaluate("[...document.querySelectorAll('button')].find(b=>b.textContent==='Начать поездку').click()");
      await waitFor("document.body.textContent.includes('Вы в пути')");
      await evaluate("document.querySelector('form').requestSubmit()");
      await waitFor("document.body.textContent.includes('Сейчас нет активной поездки')");
      await evaluate("location.hash='#cars'");
      await waitFor("document.querySelector('.car-card')");
      await call('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 1, mobile: false });
      assert.equal(await evaluate('document.documentElement.scrollWidth<=390'), true, 'Горизонтальное переполнение мобильного экрана');
      const mobile = await call('Page.captureScreenshot', { format: 'png', captureBeyondViewport: false });
      await writeFile('docs/ui/client-mobile.png', Buffer.from(mobile.data, 'base64'));
    }
    if (role !== 'guest') {
      const links = await evaluate("[...document.querySelectorAll('.nav-link')].map(a=>a.hash)");
      for (const hash of links) {
        await evaluate('location.hash=' + JSON.stringify(hash));
        await waitFor("document.querySelector('.nav-link.selected')?.hash===" + JSON.stringify(hash) + " && !document.querySelector('.loading') && document.querySelector('h1')");
        assert.equal(await evaluate("document.body.textContent.includes('Не удалось открыть раздел')"), false, role + hash);
      }
    }
    assert.deepEqual(await evaluate('window.__errors'), [], role + ' errors');
    await call('Page.removeScriptToEvaluateOnNewDocument', { identifier: script.identifier });
    console.log(role + ': DOM OK');
  }
  await send('Browser.close');
} finally { browser.kill(); }
