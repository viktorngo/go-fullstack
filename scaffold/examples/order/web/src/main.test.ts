import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import {
  cancelOrder, createOrder, getOrder, listInventory, listOrders, payOrder, type Order,
} from './api/orders.js';

// The adapter is the only module that calls the API, so the tests replace it
// and start the application the way index.html does.
vi.mock('./api/orders.js', () => ({
  cancelOrder: vi.fn(), createOrder: vi.fn(), getOrder: vi.fn(), listInventory: vi.fn(), listOrders: vi.fn(), payOrder: vi.fn(),
}));

const order: Order = {
  id: 'order-1', status: 'ORDER_STATUS_RESERVED', lines: [{ sku: '<b>SKU-1</b>', quantity: 2 }], total: '500000',
};

const assign = vi.fn();

async function start(path: string) {
  // jsdom cannot navigate, so the tests look at where the page wants to go.
  vi.stubGlobal('location', { pathname: path, assign });
  await import('./main.js');
}

function button(label: string) {
  return [...document.querySelectorAll('button')].find(({ textContent }) => textContent === label);
}

// Set a field the way typing does: React tracks the value property of the
// element itself, so the test calls the setter of the prototype.
function type(field: HTMLInputElement, value: string) {
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field, value);
  field.dispatchEvent(new Event('input', { bubbles: true }));
}

function fields(name: string) {
  return [...document.querySelectorAll<HTMLInputElement>(`input[name="${name}"]`)];
}

/** openOrderForm starts the orders page and fills the first line. */
async function openOrderForm() {
  await start('/');
  await vi.waitFor(() => expect(fields('sku')).toHaveLength(1));
  type(fields('sku')[0], ' SHIRT ');
  type(fields('quantity')[0], '2');
}

const orderLinks = () => [...document.querySelectorAll('td a')].map((link) => link.getAttribute('href'));

beforeEach(() => {
  vi.resetModules();
  vi.resetAllMocks();
  document.body.innerHTML = '<div id="app"></div>';
  vi.mocked(listOrders).mockResolvedValue({ items: [], nextPageToken: undefined });
  vi.mocked(listInventory).mockResolvedValue({ items: [], nextPageToken: undefined });
  // The page of an earlier test still listens to window and may poll again.
  vi.mocked(getOrder).mockResolvedValue(order);
});

afterEach(() => {
  // Stop the polling of an order page before the next test.
  window.dispatchEvent(new Event('pagehide'));
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

test('lists orders and links to each one', async () => {
  vi.mocked(listOrders).mockResolvedValue({ items: [order], nextPageToken: undefined });
  await start('/');
  await vi.waitFor(() => expect(document.querySelector('a')?.getAttribute('href')).toBe('/orders/order-1'));
});

test('says why the orders could not be loaded', async () => {
  vi.mocked(listOrders).mockRejectedValue({ code: 403, reason: 'FORBIDDEN', message: 'not allowed' });
  await start('/');
  await vi.waitFor(() => expect(document.body.textContent).toContain('Could not load orders.'));
});

test('pays an order and shows its new status', async () => {
  vi.mocked(getOrder).mockResolvedValue(order);
  vi.mocked(payOrder).mockResolvedValue({ ...order, status: 'ORDER_STATUS_PAID' });
  await start('/orders/order-1');
  await vi.waitFor(() => expect(button('Pay')?.disabled).toBe(false));
  // The SKU is text, never markup.
  expect(document.querySelector('td')?.textContent).toBe('<b>SKU-1</b>');
  button('Pay')!.click();
  await vi.waitFor(() => expect(document.querySelector('strong')?.textContent).toBe('Paid'));
  expect(payOrder).toHaveBeenCalledWith('order-1', 'sandbox:order-1:500000');
});

test('places an order with every line and opens it', async () => {
  vi.mocked(createOrder).mockResolvedValue({ ...order, id: 'order-2' });
  await openOrderForm();
  button('Add line')!.click();
  await vi.waitFor(() => expect(fields('sku')).toHaveLength(2));
  type(fields('sku')[1], 'SOCKS');
  button('Place order')!.click();
  await vi.waitFor(() => expect(assign).toHaveBeenCalledWith('/orders/order-2'));
  expect(createOrder).toHaveBeenCalledExactlyOnceWith([{ sku: 'SHIRT', quantity: 2 }, { sku: 'SOCKS', quantity: 1 }]);
});

test('a page restored after an order was placed can place another one', async () => {
  vi.mocked(createOrder).mockResolvedValue({ ...order, id: 'order-2' });
  await openOrderForm();
  button('Place order')!.click();
  await vi.waitFor(() => expect(assign).toHaveBeenCalledWith('/orders/order-2'));
  // Until the browser leaves the page, a second click must not order again.
  expect(button('Place order')?.disabled).toBe(true);
  vi.mocked(listOrders).mockResolvedValue({ items: [{ ...order, id: 'order-2' }], nextPageToken: undefined });
  // Back restores the page as it was left, from the back/forward cache.
  window.dispatchEvent(Object.assign(new Event('pageshow'), { persisted: true }));
  await vi.waitFor(() => expect(button('Place order')?.disabled).toBe(false));
  await vi.waitFor(() => expect(orderLinks()).toStrictEqual(['/orders/order-2']));
});

test('says why an order was not placed and lets the user try again', async () => {
  vi.mocked(createOrder).mockRejectedValueOnce({ code: 404, reason: 'INVENTORY_NOT_FOUND' });
  await openOrderForm();
  button('Place order')!.click();
  await vi.waitFor(() => expect(document.querySelector('[role=alert]')?.textContent)
    .toBe('Could not place the order. One of the SKUs is not in the catalog.'));
  expect(assign).not.toHaveBeenCalled();
  await vi.waitFor(() => expect(button('Place order')?.disabled).toBe(false));
  vi.mocked(createOrder).mockResolvedValue({ ...order, id: 'order-2' });
  button('Place order')!.click();
  await vi.waitFor(() => expect(assign).toHaveBeenCalledWith('/orders/order-2'));
});

test('sends one order when the form is submitted twice', async () => {
  vi.mocked(createOrder).mockReturnValue(new Promise(() => {}));
  await openOrderForm();
  button('Place order')!.click();
  await vi.waitFor(() => expect(button('Place order')?.disabled).toBe(true));
  // Enter in a field submits the form without the button.
  document.querySelector('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
  await Promise.resolve();
  expect(createOrder).toHaveBeenCalledTimes(1);
});

test('keeps the orders of the last filter when an earlier answer arrives late', async () => {
  let answerFirst!: (page: { items: Order[]; nextPageToken: undefined }) => void;
  vi.mocked(listOrders).mockReturnValueOnce(new Promise((resolve) => { answerFirst = resolve; }));
  vi.mocked(listOrders).mockResolvedValueOnce({ items: [{ ...order, id: 'paid' }], nextPageToken: undefined });
  await start('/');
  await vi.waitFor(() => expect(listOrders).toHaveBeenCalledTimes(1));
  const filter = document.querySelector('select')!;
  filter.value = 'ORDER_STATUS_PAID';
  filter.dispatchEvent(new Event('change', { bubbles: true }));
  await vi.waitFor(() => expect(orderLinks()).toStrictEqual(['/orders/paid']));
  expect(vi.mocked(listOrders).mock.lastCall?.[0]).toBe('ORDER_STATUS_PAID');
  answerFirst({ items: [order], nextPageToken: undefined });
  await new Promise((resolve) => { setTimeout(resolve, 20); });
  expect(orderLinks()).toStrictEqual(['/orders/paid']);
});

test('adds the next page of orders and of stock', async () => {
  vi.mocked(listOrders).mockResolvedValueOnce({ items: [order], nextPageToken: 'orders-2' });
  vi.mocked(listOrders).mockResolvedValueOnce({ items: [{ ...order, id: 'order-2' }], nextPageToken: undefined });
  vi.mocked(listInventory).mockResolvedValueOnce({ items: [{ sku: 'SHIRT' }], nextPageToken: 'items-2' });
  vi.mocked(listInventory).mockResolvedValueOnce({ items: [{ sku: 'SOCKS' }], nextPageToken: undefined });
  await start('/');
  await vi.waitFor(() => expect(button('Load more orders')?.disabled).toBe(false));
  button('Load more orders')!.click();
  await vi.waitFor(() => expect(orderLinks()).toStrictEqual(['/orders/order-1', '/orders/order-2']));
  expect(listOrders).toHaveBeenLastCalledWith(undefined, 'orders-2');
  await vi.waitFor(() => expect(button('Load more items')?.disabled).toBe(false));
  button('Load more items')!.click();
  await vi.waitFor(() => expect([...document.querySelectorAll('datalist option')].map((option) => option.getAttribute('value')))
    .toStrictEqual(['SHIRT', 'SOCKS']));
  expect(listInventory).toHaveBeenLastCalledWith('items-2');
});

test('cancels an order and shows why it was cancelled', async () => {
  vi.mocked(getOrder).mockResolvedValue(order);
  vi.mocked(cancelOrder).mockResolvedValue({ ...order, status: 'ORDER_STATUS_CANCELLED', cancelReason: 'CANCEL_REASON_CUSTOMER' });
  await start('/orders/order-1');
  await vi.waitFor(() => expect(button('Cancel order')?.disabled).toBe(false));
  button('Cancel order')!.click();
  await vi.waitFor(() => expect(document.querySelector('strong')?.textContent).toBe('Cancelled: cancelled by the customer'));
  expect(cancelOrder).toHaveBeenCalledWith('order-1');
  expect(payOrder).not.toHaveBeenCalled();
});

test('says why an action failed and allows it again', async () => {
  vi.mocked(getOrder).mockResolvedValue(order);
  vi.mocked(payOrder).mockRejectedValue({ code: 409, reason: 'ORDER_VERSION_CONFLICT' });
  await start('/orders/order-1');
  await vi.waitFor(() => expect(button('Pay')?.disabled).toBe(false));
  button('Pay')!.click();
  await vi.waitFor(() => expect(document.querySelector('[role=alert]')?.textContent)
    .toBe('The order changed at the same time. Try again.'));
  await vi.waitFor(() => expect(button('Pay')?.disabled).toBe(false));
});

test('says why an order could not be loaded and keeps polling', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  vi.mocked(getOrder).mockRejectedValueOnce({ code: 503, reason: 'UNAVAILABLE' });
  vi.mocked(getOrder).mockResolvedValueOnce(order);
  await start('/orders/order-1');
  await vi.waitFor(() => expect(document.querySelector('[role=status]')?.textContent)
    .toBe('Could not load the order. The API refused the request (503 UNAVAILABLE).'));
  await vi.advanceTimersByTimeAsync(2000);
  await vi.waitFor(() => expect(document.querySelector('strong')?.textContent).toBe('Reserved'));
  expect(document.querySelector('[role=status]')?.textContent).toBe('Checking for updates every few seconds…');
});
