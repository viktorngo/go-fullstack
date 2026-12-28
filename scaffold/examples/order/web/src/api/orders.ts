import {
  inventoryServiceListInventoryItems,
  orderServiceCancelOrder,
  orderServiceCreateOrder,
  orderServiceGetOrder,
  orderServiceListOrders,
  orderServicePayOrder,
  type OrderV1InventoryItem,
  type OrderV1Order,
  type OrderV1OrderLine,
} from './generated/index.js';

export type { OrderV1InventoryItem as InventoryItem, OrderV1Order as Order, OrderV1OrderLine as OrderLine };
export type OrderStatus = NonNullable<OrderV1Order['status']>;
export type NewOrderLine = { sku: string; quantity: number };

// Every call throws the API error body (code, reason, message) on a non-2xx
// response; errorMessage in src/lib/order-view.ts turns it into text for the page.

export async function listOrders(status?: OrderStatus, pageToken?: string) {
  const { data } = await orderServiceListOrders({
    query: {
      orderBy: 'created_at desc',
      ...(status ? { filter: `status = ${status}` } : {}),
      ...(pageToken ? { pageToken } : {}),
    },
    throwOnError: true,
  });
  return { items: data.orders ?? [], nextPageToken: data.nextPageToken || undefined };
}

export async function getOrder(id: string): Promise<OrderV1Order> {
  const { data } = await orderServiceGetOrder({ path: { id }, throwOnError: true });
  return data;
}

// A failed createOrder may still have placed the order: the reply can be lost.
// The same lines are therefore sent again with the same request id, for which
// the API returns the order it already placed. Other lines are a new order.
let unanswered: { lines: string; requestId: string } | undefined;

export async function createOrder(lines: NewOrderLine[]): Promise<OrderV1Order> {
  const key = JSON.stringify(lines);
  if (unanswered?.lines !== key) unanswered = { lines: key, requestId: newRequestId() };
  const { data } = await orderServiceCreateOrder({
    body: { lines }, query: { requestId: unanswered.requestId }, throwOnError: true,
  });
  unanswered = undefined;
  return data;
}

// newRequestId is a random UUID (version 4). crypto.randomUUID exists only on
// HTTPS and localhost; getRandomValues works on every origin.
function newRequestId(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = [...bytes].map((byte) => byte.toString(16).padStart(2, '0')).join('');
  return hex.replace(/^(.{8})(.{4})(.{4})(.{4})(.{12})$/, '$1-$2-$3-$4-$5');
}

// The API marks the order PAID only when the payment gateway confirms the
// payment that paymentReference names.
export async function payOrder(id: string, paymentReference: string): Promise<OrderV1Order> {
  const { data } = await orderServicePayOrder({ path: { id }, body: { id, paymentReference }, throwOnError: true });
  return data;
}

export async function cancelOrder(id: string): Promise<OrderV1Order> {
  const { data } = await orderServiceCancelOrder({ path: { id }, body: { id }, throwOnError: true });
  return data;
}

export async function listInventory(pageToken?: string) {
  const { data } = await inventoryServiceListInventoryItems({
    query: { orderBy: 'sku', ...(pageToken ? { pageToken } : {}) },
    throwOnError: true,
  });
  return { items: data.inventoryItems ?? [], nextPageToken: data.nextPageToken || undefined };
}
