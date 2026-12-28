// Presentation logic of the pages. It never calls the API: the pages call
// src/api/orders.ts and use these helpers to show the result.
import type { Order, OrderLine, OrderStatus } from '../api/orders.js';

// int64 fields (money, version) arrive as decimal strings in JSON. They are
// read with BigInt, never Number, which loses precision above 2^53.
function toBigInt(value: string | number | undefined): bigint | undefined {
  if (typeof value === 'number') return Number.isSafeInteger(value) ? BigInt(value) : undefined;
  if (value === undefined || !/^-?\d+$/.test(value.trim())) return undefined;
  return BigInt(value.trim());
}

/** formatMoney renders whole VNĐ (minor units, no decimals) as `1.234.567 VNĐ`. */
export function formatMoney(value: string | number | undefined): string {
  const amount = toBigInt(value ?? '0');
  if (amount === undefined) return '—';
  const digits = (amount < 0n ? -amount : amount).toString().replace(/\B(?=(\d{3})+(?!\d))/g, '.');
  return `${amount < 0n ? '-' : ''}${digits} VNĐ`;
}

/** lineAmount is quantity * unit_price, computed exactly in BigInt; '' (shown as —) when either is invalid. */
export function lineAmount(line: OrderLine): string {
  const price = toBigInt(line.unitPrice ?? '0');
  const quantity = toBigInt(line.quantity ?? 0);
  return price === undefined || quantity === undefined ? '' : (price * quantity).toString();
}

/** latestOrder keeps the order with the higher version, so a slow poll cannot undo a newer reply. */
export function latestOrder(current: Order | undefined, next: Order): Order {
  if (!current || current.id !== next.id) return next;
  const now = toBigInt(current.version) ?? 0n;
  const then = toBigInt(next.version) ?? 0n;
  return then >= now ? next : current;
}

export const statuses: { value: OrderStatus; label: string }[] = [
  { value: 'ORDER_STATUS_PENDING', label: 'Pending' },
  { value: 'ORDER_STATUS_RESERVED', label: 'Reserved' },
  { value: 'ORDER_STATUS_PAID', label: 'Paid' },
  { value: 'ORDER_STATUS_FULFILLED', label: 'Fulfilled' },
  { value: 'ORDER_STATUS_CANCELLED', label: 'Cancelled' },
];

export function statusLabel(status: OrderStatus | undefined): string {
  return statuses.find(({ value }) => value === status)?.label ?? 'Unknown';
}

const cancelReasons: Record<string, string> = {
  CANCEL_REASON_OUT_OF_STOCK: 'not enough stock',
  CANCEL_REASON_PAYMENT_TIMEOUT: 'not paid in time',
  CANCEL_REASON_EXPIRED: 'expired while pending',
  CANCEL_REASON_CUSTOMER: 'cancelled by the customer',
};

/** orderSummary is the status line of an order, with the reason when it was cancelled. */
export function orderSummary(order: Order): string {
  const reason = order.status === 'ORDER_STATUS_CANCELLED' && cancelReasons[order.cancelReason ?? ''];
  return reason ? `Cancelled: ${reason}` : statusLabel(order.status);
}

/** maxQuantity is the largest quantity the API accepts: quantity is an int32. */
export const maxQuantity = 2147483647;

/** maxLines is the most lines the API accepts in one order. */
export const maxLines = 100;

/**
 * checkLines finds what the API would reject in a new order before it is
 * sent, so the form can say which line is wrong. It returns '' when the
 * lines look valid.
 */
export function checkLines(lines: { sku: string; quantity: number }[]): string {
  if (lines.length === 0) return 'Add at least one line.';
  if (lines.length > maxLines) return `An order has at most ${maxLines} lines.`;
  for (const [i, { sku, quantity }] of lines.entries()) {
    const line = `Line ${i + 1}`;
    if (!sku.trim()) return `${line}: enter a SKU.`;
    if (!Number.isInteger(quantity) || quantity < 1 || quantity > maxQuantity) {
      return `${line}: the quantity must be a whole number from 1 to ${maxQuantity}.`;
    }
  }
  return '';
}

/** emptyOrdersText is the empty-list text: a filter can hide orders that exist. */
export function emptyOrdersText(status: OrderStatus | '' | undefined): string {
  return status ? 'No orders match this filter.' : 'No orders yet.';
}

export function isTerminal(status: OrderStatus | undefined): boolean {
  return status === 'ORDER_STATUS_FULFILLED' || status === 'ORDER_STATUS_CANCELLED';
}

/** canPay mirrors the server: only a RESERVED order can be paid. */
export function canPay(status: OrderStatus | undefined): boolean {
  return status === 'ORDER_STATUS_RESERVED';
}

/**
 * sandboxReference names a captured payment of the order for the payment
 * sandbox of the API (data.payment.sandbox). Replace it with the reference
 * your gateway's checkout returns once the customer has paid.
 */
export function sandboxReference(order: Order): string {
  return `sandbox:${order.id ?? ''}:${order.total ?? '0'}`;
}

/** canCancel mirrors the server: a customer cancels only PENDING or RESERVED orders. */
export function canCancel(status: OrderStatus | undefined): boolean {
  return status === 'ORDER_STATUS_PENDING' || status === 'ORDER_STATUS_RESERVED';
}

export type Step = { label: string; state: 'done' | 'current' | 'next' };

/** lifecycle lists PENDING → RESERVED → PAID → FULFILLED with the order's place in it. */
export function lifecycle(status: OrderStatus | undefined): Step[] {
  const path = statuses.slice(0, 4);
  const at = path.findIndex(({ value }) => value === status);
  return path.map(({ label }, i) => ({ label, state: i < at ? 'done' : i === at ? 'current' : 'next' }));
}

const reasons: Record<string, string> = {
  ORDER_NOT_FOUND: 'This order does not exist or belongs to another customer.',
  ORDER_INVALID_TRANSITION: 'The order’s status no longer allows this action.',
  ORDER_PAYMENT_NOT_CONFIRMED: 'The payment of this order is not confirmed. If you have paid, try again in a moment.',
  ORDER_PAYMENT_UNAVAILABLE: 'Payments are not available right now. Try again later.',
  ORDER_OUT_OF_STOCK: 'There is not enough stock for one of the lines.',
  ORDER_VERSION_CONFLICT: 'The order changed at the same time. Try again.',
  INVENTORY_NOT_FOUND: 'One of the SKUs is not in the catalog.',
  INVENTORY_INVALID_ADJUSTMENT: 'The stock adjustment is not valid.',
  INVALID_ARGUMENT: 'Check the order: every line needs a SKU and a quantity of at least 1, and a SKU may appear only once.',
  TOKEN_REQUIRED: 'The API requires sign-in, and this page sends no access token.',
  INVALID_TOKEN: 'The access token is not valid. Sign in again.',
  CALLER_REQUIRED: 'The API requires sign-in, and this page sends no access token.',
  INSUFFICIENT_SCOPE: 'Your access token does not allow this action.',
  CODEC: 'The API could not read the request. Check that every quantity is a whole number.',
};

type ApiError = { code?: number; reason?: string; message?: string };

function apiError(error: unknown): ApiError | undefined {
  return typeof error === 'object' && error !== null && ('reason' in error || 'code' in error)
    ? error as ApiError
    : undefined;
}

/** errorMessage maps an API error reason to text; anything else means the API is unreachable. */
export function errorMessage(error: unknown): string {
  const api = apiError(error);
  if (!api) return 'Could not reach the REST API. Check that it is running.';
  return reasons[api.reason ?? ''] ?? `The API refused the request (${api.code ?? 'error'}${api.reason ? ` ${api.reason}` : ''}).`;
}

/** retryable is true for errors a later poll may not see: network failures, conflicts, server errors. */
export function retryable(error: unknown): boolean {
  const code = apiError(error)?.code;
  return code === undefined || code === 409 || code === 429 || code >= 500;
}

export const pollInterval = 2000;

/**
 * watchOrder calls get every interval and reports each order until the order
 * reaches a terminal status, get fails with a non-retryable error, or the
 * returned stop function is called. Nothing is reported after stop.
 */
export function watchOrder(
  get: () => Promise<Order>,
  onOrder: (order: Order) => void,
  onError: (error: unknown) => void,
  interval = pollInterval,
): () => void {
  let stopped = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  async function poll() {
    let again = true;
    try {
      const order = await get();
      if (stopped) return;
      onOrder(order);
      again = !isTerminal(order.status);
    } catch (error) {
      if (stopped) return;
      onError(error);
      again = retryable(error);
    }
    if (again && !stopped) timer = setTimeout(() => void poll(), interval);
  }
  void poll();
  return () => {
    stopped = true;
    clearTimeout(timer);
  };
}

/** PageEvents is the part of window that keepWatching listens on. */
export type PageEvents = Pick<EventTarget, 'addEventListener' | 'removeEventListener'>;

/**
 * keepWatching runs start (for example a watchOrder call) while the page is
 * shown. It stops on pagehide and starts again when the browser restores the
 * page from the back/forward cache, so a restored page polls again instead of
 * showing a stale status. The returned function stops it for good.
 */
export function keepWatching(page: PageEvents, start: () => () => void): () => void {
  let stop: (() => void) | undefined = start();
  const hide = () => {
    stop?.();
    stop = undefined;
  };
  const show = (event: Event) => {
    if ('persisted' in event && event.persisted && !stop) stop = start();
  };
  page.addEventListener('pagehide', hide);
  page.addEventListener('pageshow', show);
  return () => {
    hide();
    page.removeEventListener('pagehide', hide);
    page.removeEventListener('pageshow', show);
  };
}

/**
 * onRestore runs restored once, when the browser restores the page from the
 * back/forward cache. The page comes back as it was left, so what a page
 * locked before it navigated away must be unlocked here.
 */
export function onRestore(page: PageEvents, restored: () => void): void {
  const show = (event: Event) => {
    if (!('persisted' in event && event.persisted)) return;
    page.removeEventListener('pageshow', show);
    restored();
  };
  page.addEventListener('pageshow', show);
}

/** orderPath and parseRoute are the two pages: `/` and `/orders/<id>`. */
export function orderPath(id: string): string {
  return `/orders/${encodeURIComponent(id)}`;
}

export function parseRoute(pathname: string): { page: 'orders' } | { page: 'order'; id: string } {
  const match = /^\/orders\/([^/]+)\/?$/.exec(pathname);
  if (!match) return { page: 'orders' };
  try {
    return { page: 'order', id: decodeURIComponent(match[1]) };
  } catch {
    return { page: 'orders' };
  }
}

export function formatTime(value: string | undefined): string {
  const date = value ? new Date(value) : undefined;
  return date && !Number.isNaN(date.getTime())
    ? date.toLocaleString('en-GB', { dateStyle: 'short', timeStyle: 'short' })
    : '';
}

export function shortId(id: string | undefined): string {
  return id ? id.slice(-8) : '';
}
