import { test } from 'node:test';
import assert from 'node:assert/strict';
import { command, request, setUserScope, clearCommands } from '../web/assets/api.js';
import { money } from '../web/assets/ui.js';

globalThis.window = new EventTarget();
globalThis.sessionStorage = {};
Object.defineProperties(sessionStorage, {
  getItem: { value: key => sessionStorage[key] ?? null },
  setItem: { value: (key, value) => { sessionStorage[key] = value; } },
  removeItem: { value: key => { delete sessionStorage[key]; } },
});

test('Команда после обрыва связи повторяется с прежним ключом, после успеха — с новым', async () => {
  clearCommands(); setUserScope('7');
  const keys = [];
  let attempts = 0;
  globalThis.fetch = async (url, options) => {
    keys.push(options.headers['Idempotency-Key']);
    assert.equal(options.credentials, 'same-origin');
    assert.deepEqual(JSON.parse(options.body), { car_vin: 'XTA00000000000001' });
    if (++attempts === 1) throw new Error('Соединение оборвано после COMMIT');
    return new Response('{"id":"9007199254740993"}', { status: 201 });
  };
  await assert.rejects(command('/bookings', { car_vin: 'XTA00000000000001' }));
  const replay = await command('/bookings', { car_vin: 'XTA00000000000001' });
  assert.equal(replay.id, '9007199254740993');
  await command('/bookings', { car_vin: 'XTA00000000000001' });
  assert.equal(keys[0], keys[1]);
  assert.notEqual(keys[1], keys[2]);
});

test('Ошибка 5xx сохраняет ключ; окончательный конфликт 409 освобождает его', async () => {
  clearCommands();
  const keys = [];
  let status = 500;
  globalThis.fetch = async (url, options) => {
    keys.push(options.headers['Idempotency-Key']);
    return new Response('{"message":"Ошибка"}', { status });
  };
  await assert.rejects(command('/trips/5/finish', { latitude: 55, longitude: 37 }));
  status = 409;
  await assert.rejects(command('/trips/5/finish', { latitude: 55, longitude: 37 }));
  await assert.rejects(command('/trips/5/finish', { latitude: 55, longitude: 37 }));
  assert.equal(keys[0], keys[1]);
  assert.notEqual(keys[1], keys[2]);
});

test('Пароль входа не попадает в sessionStorage; 204 не разбирается как JSON', async () => {
  clearCommands();
  globalThis.fetch = async () => new Response(null, { status: 204 });
  assert.equal(await request('/auth/logout', { method: 'POST', body: {} }), null);
  await request('/auth/login', { method: 'POST', body: { email: 'x@example.test', password: 'private-password' } });
  assert.deepEqual(Object.keys(sessionStorage), []);
});

test('Формат денег сохраняет копейки и знак, неточные JS-числа отклоняются', () => {
  assert.equal(money(12345), '123,45 ₽');
  assert.equal(money(-1), '−0,01 ₽');
  assert.equal(money('9007199254740993').replaceAll('\u00a0', ' '), '90 071 992 547 409,93 ₽');
  assert.equal(money(9007199254740992), 'Сумма вне диапазона');
});
