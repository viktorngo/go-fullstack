import { expect, test } from 'vitest';
import { errorMessage, formatMoney } from '../lib/order-view.js';
import { client } from './generated/client.gen.js';
import { cancelOrder, createOrder, getOrder, listInventory, listOrders, payOrder } from './orders.js';

// The tests answer the SDK's requests themselves: the adapter runs for real.
function answer(reply: (request: Request, url: URL) => Response | Promise<Response>) {
  client.setConfig({
    baseUrl: 'http://example.test',
    fetch: async (input) => {
      const request = input as Request;
      return reply(request, new URL(request.url));
    },
  });
}

test('the adapter sends order requests and throws the API error body', async () => {
  const seen: unknown[] = [];
  answer(async (request, url) => {
    const body = request.method === 'POST' ? await request.json() : undefined;
    seen.push([request.method, url.pathname + url.search, body]);
    if (url.pathname.endsWith('/pay')) {
      return Response.json({ code: 412, reason: 'ORDER_INVALID_TRANSITION', message: 'order status does not allow this change' }, { status: 412 });
    }
    if (url.pathname === '/v1/orders/create') {
      return Response.json({ code: 400, reason: 'INVALID_ARGUMENT', message: 'invalid order argument' }, { status: 400 });
    }
    return Response.json({ id: 'o1', status: 'ORDER_STATUS_CANCELLED', total: '1234567', version: '3' });
  });
  const create = await createOrder([{ sku: 'SHIRT', quantity: 0 }]).catch((error) => error);
  expect(errorMessage(create)).toBe(errorMessage({ reason: 'INVALID_ARGUMENT' }));
  await expect(payOrder('o1')).rejects.toStrictEqual({ code: 412, reason: 'ORDER_INVALID_TRANSITION', message: 'order status does not allow this change' });
  const cancelled = await cancelOrder('o1');
  expect(formatMoney(cancelled.total)).toBe('1.234.567 VNĐ');
  await getOrder('o1');
  await listOrders();
  expect(seen).toStrictEqual([
    ['POST', '/v1/orders/create', { lines: [{ sku: 'SHIRT', quantity: 0 }] }],
    ['POST', '/v1/orders/o1/pay', { id: 'o1' }],
    ['POST', '/v1/orders/o1/cancel', { id: 'o1' }],
    ['GET', '/v1/orders/o1', undefined],
    ['GET', '/v1/orders/list?orderBy=created_at%20desc', undefined],
  ]);
});

test('the adapter keeps the SDK page token and filter and can retry a failed next page', async () => {
  const requests: unknown[] = [];
  const pageToken = 'offset+20/=';
  const status = 'ORDER_STATUS_RESERVED';
  const firstItems = Array.from({ length: 20 }, (_, i) => ({ id: String(i + 1) }));
  answer((_, url) => {
    expect(url.pathname).toBe('/v1/orders/list');
    expect(url.searchParams.get('filter')).toBe(`status = ${status}`);
    expect(url.searchParams.get('orderBy')).toBe('created_at desc');
    requests.push(url.searchParams.get('pageToken'));
    if (requests.length === 1) return Response.json({ orders: firstItems, nextPageToken: pageToken });
    if (requests.length === 2) return Response.json({ message: 'try again' }, { status: 503 });
    // Kratos emits unpopulated fields: the last page has an empty token.
    return Response.json({ orders: [{ id: '21' }], nextPageToken: '' });
  });
  const first = await listOrders(status);
  expect(first).toStrictEqual({ items: firstItems, nextPageToken: pageToken });
  await expect(listOrders(status, first.nextPageToken)).rejects.toStrictEqual({ message: 'try again' });
  const last = await listOrders(status, first.nextPageToken);
  expect(last).toStrictEqual({ items: [{ id: '21' }], nextPageToken: undefined });
  expect(requests).toStrictEqual([null, pageToken, pageToken]);

  const inventory: unknown[] = [];
  answer((_, url) => {
    expect(url.pathname).toBe('/v1/inventory-items/list');
    expect(url.searchParams.get('filter')).toBeNull();
    inventory.push(url.searchParams.get('pageToken'));
    return Response.json(inventory.length === 1
      ? { inventoryItems: [{ sku: 'SHIRT' }], nextPageToken: 'next' }
      : { inventoryItems: [{ sku: 'SOCKS' }] });
  });
  const items = await listInventory();
  expect(items).toStrictEqual({ items: [{ sku: 'SHIRT' }], nextPageToken: 'next' });
  expect(await listInventory(items.nextPageToken)).toStrictEqual({ items: [{ sku: 'SOCKS' }], nextPageToken: undefined });
  expect(inventory).toStrictEqual([null, 'next']);
});
