import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { Order, OrderStatus } from '../api/orders.js';
import {
  canCancel, canPay, checkLines, emptyOrdersText, errorMessage, formatMoney, isTerminal, keepWatching, latestOrder,
  lifecycle, lineAmount, onRestore, orderPath, orderSummary, parseRoute, retryable, watchOrder,
} from './order-view.js';

const statuses: OrderStatus[] = ['ORDER_STATUS_PENDING', 'ORDER_STATUS_RESERVED', 'ORDER_STATUS_PAID', 'ORDER_STATUS_FULFILLED', 'ORDER_STATUS_CANCELLED'];

const fakeOrder = (fields: Partial<Order>): Order => ({ lines: [], ...fields });

describe('int64 strings', () => {
  test('money is whole VNĐ with dot separators', () => {
    expect(formatMoney('1234567')).toBe('1.234.567 VNĐ');
    expect(formatMoney('0')).toBe('0 VNĐ');
    expect(formatMoney(undefined)).toBe('0 VNĐ');
    expect(formatMoney('999')).toBe('999 VNĐ');
    expect(formatMoney('-1500')).toBe('-1.500 VNĐ');
    // Above 2^53 a Number would round; BigInt keeps every digit.
    expect(formatMoney('9223372036854775807')).toBe('9.223.372.036.854.775.807 VNĐ');
    expect(formatMoney('12.5')).toBe('—');
    expect(formatMoney('abc')).toBe('—');
  });

  test('line amounts multiply exactly', () => {
    expect(lineAmount({ sku: 'A', quantity: 3, unitPrice: '150000' })).toBe('450000');
    expect(lineAmount({ sku: 'A', quantity: 2, unitPrice: '9007199254740993' })).toBe('18014398509481986');
    expect(lineAmount({ sku: 'A', quantity: 2 })).toBe('0');
    // An invalid quantity or price shows — instead of throwing while rendering.
    expect(lineAmount({ sku: 'A', quantity: 1.5, unitPrice: '100' })).toBe('');
    expect(lineAmount({ sku: 'A', quantity: Number.NaN, unitPrice: '100' })).toBe('');
    expect(lineAmount({ sku: 'A', quantity: 2, unitPrice: '1e3' })).toBe('');
    expect(formatMoney(lineAmount({ sku: 'A', quantity: 1.5, unitPrice: '100' }))).toBe('—');
  });

  test('the higher version wins, compared as integers', () => {
    const older = fakeOrder({ id: 'o', version: '9007199254740992', status: 'ORDER_STATUS_RESERVED' });
    const newer = fakeOrder({ id: 'o', version: '9007199254740993', status: 'ORDER_STATUS_PAID' });
    expect(latestOrder(undefined, older)).toBe(older);
    expect(latestOrder(older, newer)).toBe(newer);
    expect(latestOrder(newer, older)).toBe(newer);
    expect(latestOrder(fakeOrder({ id: 'o', version: '10' }), fakeOrder({ id: 'o', version: '9' })).version).toBe('10');
    expect(latestOrder(newer, fakeOrder({ id: 'other', version: '1' })).id).toBe('other');
  });
});

describe('status rules', () => {
  test('Pay and Cancel are enabled only where the server allows them', () => {
    const table = statuses.map((status) => [status, canPay(status), canCancel(status), isTerminal(status)]);
    expect(table).toStrictEqual([
      ['ORDER_STATUS_PENDING', false, true, false],
      ['ORDER_STATUS_RESERVED', true, true, false],
      ['ORDER_STATUS_PAID', false, false, false],
      ['ORDER_STATUS_FULFILLED', false, false, true],
      ['ORDER_STATUS_CANCELLED', false, false, true],
    ]);
    expect(canPay(undefined)).toBe(false);
    expect(canCancel('ORDER_STATUS_UNSPECIFIED')).toBe(false);
  });

  test('the lifecycle marks the current step', () => {
    const states = (status: OrderStatus) => lifecycle(status).map(({ state }) => state).join(' ');
    expect(lifecycle('ORDER_STATUS_PENDING').map(({ label }) => label)).toStrictEqual(['Pending', 'Reserved', 'Paid', 'Fulfilled']);
    expect(states('ORDER_STATUS_PENDING')).toBe('current next next next');
    expect(states('ORDER_STATUS_PAID')).toBe('done done current next');
    expect(states('ORDER_STATUS_FULFILLED')).toBe('done done done current');
    expect(states('ORDER_STATUS_CANCELLED')).toBe('next next next next');
  });

  test('a cancelled order shows its reason', () => {
    expect(orderSummary(fakeOrder({ status: 'ORDER_STATUS_RESERVED' }))).toBe('Reserved');
    expect(orderSummary(fakeOrder({ status: 'ORDER_STATUS_CANCELLED', cancelReason: 'CANCEL_REASON_OUT_OF_STOCK' }))).toBe('Cancelled: not enough stock');
    expect(orderSummary(fakeOrder({ status: 'ORDER_STATUS_CANCELLED', cancelReason: 'CANCEL_REASON_PAYMENT_TIMEOUT' }))).toBe('Cancelled: not paid in time');
    expect(orderSummary(fakeOrder({ status: 'ORDER_STATUS_CANCELLED', cancelReason: 'CANCEL_REASON_EXPIRED' }))).toBe('Cancelled: expired while pending');
    expect(orderSummary(fakeOrder({ status: 'ORDER_STATUS_CANCELLED', cancelReason: 'CANCEL_REASON_CUSTOMER' }))).toBe('Cancelled: cancelled by the customer');
    expect(orderSummary(fakeOrder({ status: 'ORDER_STATUS_CANCELLED' }))).toBe('Cancelled');
  });

  test('the new-order form rejects lines the API would reject', () => {
    expect(checkLines([{ sku: 'SHIRT', quantity: 1 }, { sku: 'SOCKS', quantity: 2147483647 }])).toBe('');
    expect(checkLines([])).toBe('Add at least one line.');
    const many = (count: number) => Array.from({ length: count }, (_, i) => ({ sku: `SKU-${i}`, quantity: 1 }));
    expect(checkLines(many(100))).toBe('');
    expect(checkLines(many(101))).toBe('An order has at most 100 lines.');
    expect(checkLines([{ sku: ' ', quantity: 1 }])).toBe('Line 1: enter a SKU.');
    for (const quantity of [0, -1, 1.5, Number.NaN, 2147483648]) {
      expect(checkLines([{ sku: 'SHIRT', quantity: 1 }, { sku: 'SOCKS', quantity }]), String(quantity)).toMatch(/^Line 2: the quantity must be a whole number from 1 to 2147483647\.$/);
    }
  });

  test('the empty orders text depends on the filter', () => {
    expect(emptyOrdersText('')).toBe('No orders yet.');
    expect(emptyOrdersText(undefined)).toBe('No orders yet.');
    expect(emptyOrdersText('ORDER_STATUS_PAID')).toBe('No orders match this filter.');
  });

  test('routes', () => {
    expect(parseRoute('/')).toStrictEqual({ page: 'orders' });
    expect(parseRoute('/orders/0193a1b2-c3d4')).toStrictEqual({ page: 'order', id: '0193a1b2-c3d4' });
    expect(parseRoute(orderPath('a/b'))).toStrictEqual({ page: 'order', id: 'a/b' });
    expect(parseRoute('/orders/%E0%A4%A')).toStrictEqual({ page: 'orders' });
    expect(parseRoute('/elsewhere')).toStrictEqual({ page: 'orders' });
  });
});

describe('API errors', () => {
  test('reasons map to readable text', () => {
    const message = (reason: string, code = 400) => errorMessage({ code, reason, message: 'raw' });
    expect(message('ORDER_INVALID_TRANSITION', 412)).toMatch(/status no longer allows/);
    expect(message('ORDER_OUT_OF_STOCK', 412)).toMatch(/not enough stock/);
    expect(message('INVENTORY_NOT_FOUND', 404)).toMatch(/not in the catalog/);
    expect(message('INVALID_ARGUMENT')).toMatch(/quantity of at least 1/);
    expect(message('ORDER_NOT_FOUND', 404)).toMatch(/does not exist/);
    expect(message('ORDER_PAYMENT_NOT_CONFIRMED', 412)).toMatch(/not confirmed/);
    expect(message('ORDER_PAYMENT_UNAVAILABLE', 503)).toMatch(/not available right now/);
    expect(message('ORDER_VERSION_CONFLICT', 409)).toMatch(/Try again/);
    expect(message('TOKEN_REQUIRED', 401)).toMatch(/requires sign-in/);
    expect(message('INSUFFICIENT_SCOPE', 403)).toMatch(/does not allow/);
    expect(message('CODEC')).toMatch(/could not read the request/);
    expect(message('SOMETHING_NEW', 500)).toBe('The API refused the request (500 SOMETHING_NEW).');
    expect(errorMessage(new TypeError('fetch failed'))).toMatch(/Could not reach the REST API/);
    expect(errorMessage('Bad Gateway')).toMatch(/Could not reach the REST API/);
  });

  test('only transient errors are retried', () => {
    expect(retryable(new TypeError('fetch failed'))).toBe(true);
    expect(retryable({ code: 503, reason: '' })).toBe(true);
    expect(retryable({ code: 409, reason: 'ORDER_VERSION_CONFLICT' })).toBe(true);
    expect(retryable({ code: 404, reason: 'ORDER_NOT_FOUND' })).toBe(false);
    expect(retryable({ code: 401, reason: 'TOKEN_REQUIRED' })).toBe(false);
  });
});

// The polling tests move the clock by hand. The async advance also lets the
// awaited get() settle, so tick(0) waits for a reply without moving time.
const tick = (ms: number) => vi.advanceTimersByTimeAsync(ms);
const unexpected = (error: unknown) => { throw error; };

describe('polling', () => {
  beforeEach(() => { vi.useFakeTimers(); });
  afterEach(() => { vi.useRealTimers(); });

  function fakeOrders(sequence: (OrderStatus | Error | { code: number; reason: string })[]) {
    let calls = 0;
    const get = async (): Promise<Order> => {
      const next = sequence[Math.min(calls, sequence.length - 1)];
      calls++;
      if (typeof next !== 'string') throw next;
      return fakeOrder({ id: 'o1', status: next });
    };
    return { get, calls: () => calls };
  }

  test('stops at a terminal status', async () => {
    const orders = fakeOrders(['ORDER_STATUS_PENDING', 'ORDER_STATUS_RESERVED', 'ORDER_STATUS_PAID', 'ORDER_STATUS_FULFILLED']);
    const seen: unknown[] = [];
    watchOrder(orders.get, (order) => seen.push(order.status), unexpected, 2000);
    await tick(0);
    for (let i = 0; i < 6; i++) await tick(2000);
    expect(seen).toStrictEqual(['ORDER_STATUS_PENDING', 'ORDER_STATUS_RESERVED', 'ORDER_STATUS_PAID', 'ORDER_STATUS_FULFILLED']);
    expect(orders.calls()).toBe(4);
  });

  test('stops at a cancelled order', async () => {
    const orders = fakeOrders(['ORDER_STATUS_PENDING', 'ORDER_STATUS_CANCELLED', 'ORDER_STATUS_CANCELLED']);
    watchOrder(orders.get, () => {}, unexpected, 2000);
    await tick(0);
    for (let i = 0; i < 4; i++) await tick(2000);
    expect(orders.calls()).toBe(2);
  });

  test('stop ends polling and drops a reply still in flight', async () => {
    let release = () => {};
    let calls = 0;
    const seen: unknown[] = [];
    const get = (): Promise<Order> => {
      calls++;
      return calls === 1
        ? Promise.resolve(fakeOrder({ id: 'o1', status: 'ORDER_STATUS_PENDING' }))
        : new Promise((resolve) => { release = () => resolve(fakeOrder({ id: 'o1', status: 'ORDER_STATUS_RESERVED' })); });
    };
    const stop = watchOrder(get, (order) => seen.push(order.status), unexpected, 2000);
    await tick(0);
    await tick(2000);
    expect(calls).toBe(2);
    stop();
    release();
    await tick(10000);
    expect(seen).toStrictEqual(['ORDER_STATUS_PENDING']);
    expect(calls).toBe(2);
  });

  test('stop before the next tick cancels the timer', async () => {
    const orders = fakeOrders(['ORDER_STATUS_PENDING']);
    const stop = watchOrder(orders.get, () => {}, unexpected, 2000);
    await tick(0);
    stop();
    await tick(10000);
    expect(orders.calls()).toBe(1);
  });

  test('retries transient errors and stops on a missing order', async () => {
    const orders = fakeOrders([new TypeError('fetch failed'), 'ORDER_STATUS_PENDING', { code: 404, reason: 'ORDER_NOT_FOUND' }]);
    const errors: string[] = [];
    const seen: unknown[] = [];
    watchOrder(orders.get, (order) => seen.push(order.status), (error) => errors.push(errorMessage(error)), 2000);
    await tick(0);
    for (let i = 0; i < 5; i++) await tick(2000);
    expect(seen).toStrictEqual(['ORDER_STATUS_PENDING']);
    expect(errors).toHaveLength(2);
    expect(errors[1]).toMatch(/does not exist/);
    expect(orders.calls()).toBe(3);
  });
});

describe('back/forward cache', () => {
  beforeEach(() => { vi.useFakeTimers(); });
  afterEach(() => { vi.useRealTimers(); });

  const pageshow = (persisted: boolean) => Object.assign(new Event('pageshow'), { persisted });

  test('keepWatching stops on pagehide and starts again on a restored page', () => {
    const page = new EventTarget();
    const runs: { stopped: number }[] = [];
    const stops = () => runs.map(({ stopped }) => stopped);
    const stop = keepWatching(page, () => {
      const run = { stopped: 0 };
      runs.push(run);
      return () => { run.stopped++; };
    });
    expect(runs).toHaveLength(1);
    page.dispatchEvent(new Event('pagehide'));
    expect(stops()).toStrictEqual([1]);
    page.dispatchEvent(pageshow(false));
    expect(runs, 'a fresh load is not a restore').toHaveLength(1);
    page.dispatchEvent(pageshow(true));
    expect(runs).toHaveLength(2);
    page.dispatchEvent(pageshow(true));
    expect(runs, 'a running watch is not started twice').toHaveLength(2);
    stop();
    expect(stops()).toStrictEqual([1, 1]);
    page.dispatchEvent(pageshow(true));
    page.dispatchEvent(new Event('pagehide'));
    expect(runs, 'stop removes the listeners').toHaveLength(2);
    expect(stops()).toStrictEqual([1, 1]);
  });

  test('onRestore runs once, on a restored page only', () => {
    const page = new EventTarget();
    let runs = 0;
    onRestore(page, () => { runs++; });
    page.dispatchEvent(pageshow(false));
    expect(runs, 'a fresh load is not a restore').toBe(0);
    page.dispatchEvent(pageshow(true));
    page.dispatchEvent(pageshow(true));
    expect(runs).toBe(1);
  });

  test('a restored order page polls again and shows the new status', async () => {
    const page = new EventTarget();
    let status: OrderStatus = 'ORDER_STATUS_PENDING';
    let calls = 0;
    const seen: unknown[] = [];
    const get = async (): Promise<Order> => {
      calls++;
      return fakeOrder({ id: 'o1', status });
    };
    const stop = keepWatching(page, () => watchOrder(get, (order) => seen.push(order.status), unexpected, 2000));
    await tick(0);
    expect(calls).toBe(1);
    // The user leaves the page: no polling while it sits in the cache.
    page.dispatchEvent(new Event('pagehide'));
    status = 'ORDER_STATUS_RESERVED';
    await tick(10000);
    expect(calls).toBe(1);
    // Back restores the page: it polls at once and keeps polling.
    page.dispatchEvent(pageshow(true));
    await tick(0);
    expect(seen).toStrictEqual(['ORDER_STATUS_PENDING', 'ORDER_STATUS_RESERVED']);
    status = 'ORDER_STATUS_CANCELLED';
    await tick(2000);
    await tick(10000);
    expect(seen).toStrictEqual(['ORDER_STATUS_PENDING', 'ORDER_STATUS_RESERVED', 'ORDER_STATUS_CANCELLED']);
    expect(calls).toBe(3);
    stop();
  });
});
