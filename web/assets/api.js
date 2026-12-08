export class APIError extends Error {
    constructor(message, status = 0, details = {}) {
        super(message);
        this.status = status;
        this.details = details;
    }
}
let userScope = 'guest';
export function setUserScope(id) { userScope = String(id || 'guest'); }
export async function request(path, { method = 'GET', body, headers = {} } = {}) {
    const options = { method, credentials: 'same-origin', headers: { ...headers } };
    if (body !== undefined) {
        if (typeof body === 'string') {
            options.body = body;
        }
        else {
            options.body = JSON.stringify(body);
            options.headers['Content-Type'] = 'application/json';
        }
    }
    let response;
    try {
        response = await fetch('/api/v1' + path, options);
    }
    catch {
        throw new APIError('Не удалось связаться с сервером. Повторите действие после восстановления связи.');
    }
    if (response.status === 204)
        return null;
    let result;
    try {
        result = await response.json();
    }
    catch {
        throw new APIError('Сервер вернул неожиданный ответ. Повторите запрос.', response.status);
    }
    if (!response.ok) {
        const error = new APIError(result.message || 'Не удалось выполнить запрос', response.status, result);
        if (response.status === 401)
            window.dispatchEvent(new CustomEvent('session-expired'));
        throw error;
    }
    return result;
}
export function query(values) { const params = new URLSearchParams(); for (const [key, value] of Object.entries(values)) {
    if (value !== '' && value !== undefined && value !== null)
        params.set(key, String(value));
} const text = params.toString(); return text ? '?' + text : ''; }
export async function command(path, body) {
    const scope = 'carsharing-command:' + userScope + ':' + path + ':' + JSON.stringify(body);
    let key;
    try {
        key = sessionStorage.getItem(scope);
    }
    catch { }
    if (!key) {
        key = crypto.randomUUID().replaceAll('-', '');
        try {
            sessionStorage.setItem(scope, key);
        }
        catch { }
    }
    try {
        const result = await request(path, { method: 'POST', body, headers: { 'Idempotency-Key': key } });
        try {
            sessionStorage.removeItem(scope);
        }
        catch { }
        return result;
    }
    catch (error) {
        if (error.status > 0 && error.status < 500) {
            try {
                sessionStorage.removeItem(scope);
            }
            catch { }
        }
        throw error;
    }
}
export function clearCommands() { try {
    for (const key of Object.keys(sessionStorage)) {
        if (key.startsWith('carsharing-command:'))
            sessionStorage.removeItem(key);
    }
}
catch { } }
