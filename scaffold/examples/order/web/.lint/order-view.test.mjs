import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, describe, test } from 'node:test';
import { fileURLToPath } from 'node:url';

// The SPAs keep their logic in web/orders.ts (SDK calls) and web/order-view.ts
// (formatting, button rules, errors, polling); these tests cover both.
let view;
let api;
let client;
let dir;

before(() => {
  dir = mkdtempSync(join(tmpdir(), 'frontend-order-view-'));
  const compiler = fileURLToPath(new URL('./node_modules/typescript/bin/tsc', import.meta.url));
  execFileSync(process.execPath, [
    compiler,
    fileURLToPath(new URL('../order-view.ts', import.meta.url)),
    fileURLToPath(new URL('../orders.ts', import.meta.url)),
    '--outDir', dir, '--module', 'commonjs', '--target', 'es2022', '--skipLibCheck', '--strict',
  ], { stdio: 'pipe' });
  const require = createRequire(import.meta.url);
  view = require(join(dir, 'web/order-view.js'));
  api = require(join(dir, 'web/orders.js'));
  ({ client } = require(join(dir, 'clients/typescript/generated/client.gen.js')));
});
after(() => rmSync(dir, { recursive: true, force: true }));

const statuses = ['ORDER_STATUS_PENDING', 'ORDER_STATUS_RESERVED', 'ORDER_STATUS_PAID', 'ORDER_STATUS_FULFILLED', 'ORDER_STATUS_CANCELLED'];

describe('int64 strings', () => {
  test('money is whole VNĐ with dot separators', () => {
    assert.equal(view.formatMoney('1234567'), '1.234.567 VNĐ');
    assert.equal(view.formatMoney('0'), '0 VNĐ');
    assert.equal(view.formatMoney(undefined), '0 VNĐ');
    assert.equal(view.formatMoney('999'), '999 VNĐ');
    assert.equal(view.formatMoney('-1500'), '-1.500 VNĐ');
    // Above 2^53 a Number would round; BigInt keeps every digit.
    assert.equal(view.formatMoney('9223372036854775807'), '9.223.372.036.854.775.807 VNĐ');
    assert.equal(view.formatMoney('12.5'), '—');
    assert.equal(view.formatMoney('abc'), '—');
  });

  test('line amounts multiply exactly', () => {
    assert.equal(view.lineAmount({ sku: 'A', quantity: 3, unitPrice: '150000' }), '450000');
    assert.equal(view.lineAmount({ sku: 'A', quantity: 2, unitPrice: '9007199254740993' }), '18014398509481986');
    assert.equal(view.lineAmount({ sku: 'A', quantity: 2 }), '0');
    // An invalid quantity or price shows — instead of throwing while rendering.
    assert.equal(view.lineAmount({ sku: 'A', quantity: 1.5, unitPrice: '100' }), '');
    assert.equal(view.lineAmount({ sku: 'A', quantity: Number.NaN, unitPrice: '100' }), '');
    assert.equal(view.lineAmount({ sku: 'A', quantity: 2, unitPrice: '1e3' }), '');
    assert.equal(view.formatMoney(view.lineAmount({ sku: 'A', quantity: 1.5, unitPrice: '100' })), '—');
  });

  test('the higher version wins, compared as integers', () => {
    const older = { id: 'o', version: '9007199254740992', status: 'ORDER_STATUS_RESERVED' };
    const newer = { id: 'o', version: '9007199254740993', status: 'ORDER_STATUS_PAID' };
    assert.equal(view.latestOrder(undefined, older), older);
    assert.equal(view.latestOrder(older, newer), newer);
    assert.equal(view.latestOrder(newer, older), newer);
    assert.equal(view.latestOrder({ id: 'o', version: '10' }, { id: 'o', version: '9' }).version, '10');
    assert.equal(view.latestOrder(newer, { id: 'other', version: '1' }).id, 'other');
  });
});

describe('status rules', () => {
  test('Pay and Cancel are enabled only where the server allows them', () => {
    const table = statuses.map((status) => [status, view.canPay(status), view.canCancel(status), view.isTerminal(status)]);
    assert.deepEqual(table, [
      ['ORDER_STATUS_PENDING', false, true, false],
      ['ORDER_STATUS_RESERVED', true, true, false],
      ['ORDER_STATUS_PAID', false, false, false],
      ['ORDER_STATUS_FULFILLED', false, false, true],
      ['ORDER_STATUS_CANCELLED', false, false, true],
    ]);
    assert.equal(view.canPay(undefined), false);
    assert.equal(view.canCancel('ORDER_STATUS_UNSPECIFIED'), false);
  });

  test('the lifecycle marks the current step', () => {
    const states = (status) => view.lifecycle(status).map(({ state }) => state).join(' ');
    assert.deepEqual(view.lifecycle('ORDER_STATUS_PENDING').map(({ label }) => label), ['Pending', 'Reserved', 'Paid', 'Fulfilled']);
    assert.equal(states('ORDER_STATUS_PENDING'), 'current next next next');
    assert.equal(states('ORDER_STATUS_PAID'), 'done done current next');
    assert.equal(states('ORDER_STATUS_FULFILLED'), 'done done done current');
    assert.equal(states('ORDER_STATUS_CANCELLED'), 'next next next next');
  });

  test('a cancelled order shows its reason', () => {
    assert.equal(view.orderSummary({ status: 'ORDER_STATUS_RESERVED' }), 'Reserved');
    assert.equal(view.orderSummary({ status: 'ORDER_STATUS_CANCELLED', cancelReason: 'CANCEL_REASON_OUT_OF_STOCK' }), 'Cancelled: not enough stock');
    assert.equal(view.orderSummary({ status: 'ORDER_STATUS_CANCELLED', cancelReason: 'CANCEL_REASON_PAYMENT_TIMEOUT' }), 'Cancelled: not paid in time');
    assert.equal(view.orderSummary({ status: 'ORDER_STATUS_CANCELLED', cancelReason: 'CANCEL_REASON_EXPIRED' }), 'Cancelled: expired while pending');
    assert.equal(view.orderSummary({ status: 'ORDER_STATUS_CANCELLED', cancelReason: 'CANCEL_REASON_CUSTOMER' }), 'Cancelled: cancelled by the customer');
    assert.equal(view.orderSummary({ status: 'ORDER_STATUS_CANCELLED' }), 'Cancelled');
  });

  test('the new-order form rejects lines the API would reject', () => {
    assert.equal(view.checkLines([{ sku: 'SHIRT', quantity: 1 }, { sku: 'SOCKS', quantity: 2147483647 }]), '');
    assert.equal(view.checkLines([]), 'Add at least one line.');
    assert.equal(view.checkLines([{ sku: ' ', quantity: 1 }]), 'Line 1: enter a SKU.');
    for (const quantity of [0, -1, 1.5, Number.NaN, 2147483648]) {
      assert.match(view.checkLines([{ sku: 'SHIRT', quantity: 1 }, { sku: 'SOCKS', quantity }]), /^Line 2: the quantity must be a whole number from 1 to 2147483647\.$/, String(quantity));
    }
  });

  test('the empty orders text depends on the filter', () => {
    assert.equal(view.emptyOrdersText(''), 'No orders yet.');
    assert.equal(view.emptyOrdersText(undefined), 'No orders yet.');
    assert.equal(view.emptyOrdersText('ORDER_STATUS_PAID'), 'No orders match this filter.');
  });

  test('routes', () => {
    assert.deepEqual(view.parseRoute('/'), { page: 'orders' });
    assert.deepEqual(view.parseRoute('/orders/0193a1b2-c3d4'), { page: 'order', id: '0193a1b2-c3d4' });
    assert.deepEqual(view.parseRoute(view.orderPath('a/b')), { page: 'order', id: 'a/b' });
    assert.deepEqual(view.parseRoute('/orders/%E0%A4%A'), { page: 'orders' });
    assert.deepEqual(view.parseRoute('/elsewhere'), { page: 'orders' });
  });
});

describe('API errors', () => {
  test('reasons map to readable text', () => {
    const message = (reason, code = 400) => view.errorMessage({ code, reason, message: 'raw' });
    assert.match(message('ORDER_INVALID_TRANSITION', 412), /status no longer allows/);
    assert.match(message('ORDER_OUT_OF_STOCK', 412), /not enough stock/);
    assert.match(message('INVENTORY_NOT_FOUND', 404), /not in the catalog/);
    assert.match(message('INVALID_ARGUMENT'), /quantity of at least 1/);
    assert.match(message('ORDER_NOT_FOUND', 404), /does not exist/);
    assert.match(message('ORDER_VERSION_CONFLICT', 409), /Try again/);
    assert.match(message('TOKEN_REQUIRED', 401), /requires sign-in/);
    assert.match(message('INSUFFICIENT_SCOPE', 403), /does not allow/);
    assert.match(message('CODEC'), /could not read the request/);
    assert.equal(message('SOMETHING_NEW', 500), 'The API refused the request (500 SOMETHING_NEW).');
    assert.match(view.errorMessage(new TypeError('fetch failed')), /Could not reach the REST API/);
    assert.match(view.errorMessage('Bad Gateway'), /Could not reach the REST API/);
  });

  test('only transient errors are retried', () => {
    assert.equal(view.retryable(new TypeError('fetch failed')), true);
    assert.equal(view.retryable({ code: 503, reason: '' }), true);
    assert.equal(view.retryable({ code: 409, reason: 'ORDER_VERSION_CONFLICT' }), true);
    assert.equal(view.retryable({ code: 404, reason: 'ORDER_NOT_FOUND' }), false);
    assert.equal(view.retryable({ code: 401, reason: 'TOKEN_REQUIRED' }), false);
  });

  test('the adapter sends order requests and throws the API error body', async () => {
    const seen = [];
    client.setConfig({
      baseUrl: 'http://example.test',
      fetch: async (request) => {
        const url = new URL(request.url);
        const body = request.method === 'POST' ? await request.json() : undefined;
        seen.push([request.method, url.pathname + url.search, body]);
        if (url.pathname.endsWith('/pay')) {
          return Response.json({ code: 412, reason: 'ORDER_INVALID_TRANSITION', message: 'order status does not allow this change' }, { status: 412 });
        }
        if (url.pathname === '/v1/orders/create') {
          return Response.json({ code: 400, reason: 'INVALID_ARGUMENT', message: 'invalid order argument' }, { status: 400 });
        }
        return Response.json({ id: 'o1', status: 'ORDER_STATUS_CANCELLED', total: '1234567', version: '3' });
      },
    });
    const create = await api.createOrder([{ sku: 'SHIRT', quantity: 0 }]).catch((error) => error);
    assert.equal(view.errorMessage(create), view.errorMessage({ reason: 'INVALID_ARGUMENT' }));
    const pay = await api.payOrder('o1').catch((error) => error);
    assert.deepEqual(pay, { code: 412, reason: 'ORDER_INVALID_TRANSITION', message: 'order status does not allow this change' });
    const cancelled = await api.cancelOrder('o1');
    assert.equal(view.formatMoney(cancelled.total), '1.234.567 VNĐ');
    await api.getOrder('o1');
    await api.listOrders();
    assert.deepEqual(seen, [
      ['POST', '/v1/orders/create', { lines: [{ sku: 'SHIRT', quantity: 0 }] }],
      ['POST', '/v1/orders/o1/pay', { id: 'o1' }],
      ['POST', '/v1/orders/o1/cancel', { id: 'o1' }],
      ['GET', '/v1/orders/o1', undefined],
      ['GET', '/v1/orders/list?orderBy=created_at%20desc', undefined],
    ]);
  });
});

describe('polling', () => {
  // flush lets the awaited get() settle between timer ticks.
  const flush = () => new Promise((resolve) => setImmediate(resolve));

  function fakeOrders(sequence) {
    let calls = 0;
    const get = async () => {
      const next = sequence[Math.min(calls, sequence.length - 1)];
      calls++;
      if (next instanceof Error || (typeof next === 'object' && 'code' in next)) throw next;
      return { id: 'o1', status: next };
    };
    return { get, calls: () => calls };
  }

  test('stops at a terminal status', async (t) => {
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const orders = fakeOrders(['ORDER_STATUS_PENDING', 'ORDER_STATUS_RESERVED', 'ORDER_STATUS_PAID', 'ORDER_STATUS_FULFILLED']);
    const seen = [];
    view.watchOrder(orders.get, (order) => seen.push(order.status), assert.fail, 2000);
    await flush();
    for (let i = 0; i < 6; i++) {
      t.mock.timers.tick(2000);
      await flush();
    }
    assert.deepEqual(seen, ['ORDER_STATUS_PENDING', 'ORDER_STATUS_RESERVED', 'ORDER_STATUS_PAID', 'ORDER_STATUS_FULFILLED']);
    assert.equal(orders.calls(), 4);
  });

  test('stops at a cancelled order', async (t) => {
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const orders = fakeOrders(['ORDER_STATUS_PENDING', 'ORDER_STATUS_CANCELLED', 'ORDER_STATUS_CANCELLED']);
    view.watchOrder(orders.get, () => {}, assert.fail, 2000);
    await flush();
    for (let i = 0; i < 4; i++) {
      t.mock.timers.tick(2000);
      await flush();
    }
    assert.equal(orders.calls(), 2);
  });

  test('stop ends polling and drops a reply still in flight', async (t) => {
    t.mock.timers.enable({ apis: ['setTimeout'] });
    let release;
    let calls = 0;
    const seen = [];
    const get = () => {
      calls++;
      return calls === 1
        ? Promise.resolve({ id: 'o1', status: 'ORDER_STATUS_PENDING' })
        : new Promise((resolve) => { release = () => resolve({ id: 'o1', status: 'ORDER_STATUS_RESERVED' }); });
    };
    const stop = view.watchOrder(get, (order) => seen.push(order.status), assert.fail, 2000);
    await flush();
    t.mock.timers.tick(2000);
    await flush();
    assert.equal(calls, 2);
    stop();
    release();
    await flush();
    t.mock.timers.tick(10000);
    await flush();
    assert.deepEqual(seen, ['ORDER_STATUS_PENDING']);
    assert.equal(calls, 2);
  });

  test('stop before the next tick cancels the timer', async (t) => {
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const orders = fakeOrders(['ORDER_STATUS_PENDING']);
    const stop = view.watchOrder(orders.get, () => {}, assert.fail, 2000);
    await flush();
    stop();
    t.mock.timers.tick(10000);
    await flush();
    assert.equal(orders.calls(), 1);
  });

  test('retries transient errors and stops on a missing order', async (t) => {
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const orders = fakeOrders([new TypeError('fetch failed'), 'ORDER_STATUS_PENDING', { code: 404, reason: 'ORDER_NOT_FOUND' }]);
    const errors = [];
    const seen = [];
    view.watchOrder(orders.get, (order) => seen.push(order.status), (error) => errors.push(view.errorMessage(error)), 2000);
    await flush();
    for (let i = 0; i < 5; i++) {
      t.mock.timers.tick(2000);
      await flush();
    }
    assert.deepEqual(seen, ['ORDER_STATUS_PENDING']);
    assert.equal(errors.length, 2);
    assert.match(errors[1], /does not exist/);
    assert.equal(orders.calls(), 3);
  });
});

describe('back/forward cache', () => {
  const pageshow = (persisted) => Object.assign(new Event('pageshow'), { persisted });

  test('keepWatching stops on pagehide and starts again on a restored page', () => {
    const page = new EventTarget();
    const runs = [];
    const stop = view.keepWatching(page, () => {
      const run = { stopped: 0 };
      runs.push(run);
      return () => { run.stopped++; };
    });
    assert.equal(runs.length, 1);
    page.dispatchEvent(new Event('pagehide'));
    assert.deepEqual(runs.map(({ stopped }) => stopped), [1]);
    page.dispatchEvent(pageshow(false));
    assert.equal(runs.length, 1, 'a fresh load is not a restore');
    page.dispatchEvent(pageshow(true));
    assert.equal(runs.length, 2);
    page.dispatchEvent(pageshow(true));
    assert.equal(runs.length, 2, 'a running watch is not started twice');
    stop();
    assert.deepEqual(runs.map(({ stopped }) => stopped), [1, 1]);
    page.dispatchEvent(pageshow(true));
    page.dispatchEvent(new Event('pagehide'));
    assert.equal(runs.length, 2, 'stop removes the listeners');
    assert.deepEqual(runs.map(({ stopped }) => stopped), [1, 1]);
  });

  test('a restored order page polls again and shows the new status', async (t) => {
    t.mock.timers.enable({ apis: ['setTimeout'] });
    const flush = () => new Promise((resolve) => setImmediate(resolve));
    const page = new EventTarget();
    let status = 'ORDER_STATUS_PENDING';
    let calls = 0;
    const seen = [];
    const get = async () => {
      calls++;
      return { id: 'o1', status };
    };
    const stop = view.keepWatching(page, () => view.watchOrder(get, (order) => seen.push(order.status), assert.fail, 2000));
    await flush();
    assert.equal(calls, 1);
    // The user leaves the page: no polling while it sits in the cache.
    page.dispatchEvent(new Event('pagehide'));
    status = 'ORDER_STATUS_RESERVED';
    t.mock.timers.tick(10000);
    await flush();
    assert.equal(calls, 1);
    // Back restores the page: it polls at once and keeps polling.
    page.dispatchEvent(pageshow(true));
    await flush();
    assert.deepEqual(seen, ['ORDER_STATUS_PENDING', 'ORDER_STATUS_RESERVED']);
    status = 'ORDER_STATUS_CANCELLED';
    t.mock.timers.tick(2000);
    await flush();
    t.mock.timers.tick(10000);
    await flush();
    assert.deepEqual(seen, ['ORDER_STATUS_PENDING', 'ORDER_STATUS_RESERVED', 'ORDER_STATUS_CANCELLED']);
    assert.equal(calls, 3);
    stop();
  });
});
