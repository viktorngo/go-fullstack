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
} from '../clients/typescript/generated/index.js';

export type { OrderV1InventoryItem as InventoryItem, OrderV1Order as Order, OrderV1OrderLine as OrderLine };
export type OrderStatus = NonNullable<OrderV1Order['status']>;
export type NewOrderLine = { sku: string; quantity: number };

// Every call throws the API error body (code, reason, message) on a non-2xx
// response; errorMessage in order-view.ts turns it into text for the page.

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

export async function createOrder(lines: NewOrderLine[]): Promise<OrderV1Order> {
  const { data } = await orderServiceCreateOrder({ body: { lines }, throwOnError: true });
  return data;
}

export async function payOrder(id: string): Promise<OrderV1Order> {
  const { data } = await orderServicePayOrder({ path: { id }, body: { id }, throwOnError: true });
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
