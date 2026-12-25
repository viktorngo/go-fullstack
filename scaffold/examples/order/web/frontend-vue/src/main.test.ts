import { beforeEach, expect, test, vi } from 'vitest';
import { getOrder, listInventory, listOrders, payOrder, type Order } from '../../orders.js';

// The adapter is the only module that calls the API, so the tests replace it
// and start the application the way index.html does.
vi.mock('../../orders.js', () => ({
  cancelOrder: vi.fn(), createOrder: vi.fn(), getOrder: vi.fn(), listInventory: vi.fn(), listOrders: vi.fn(), payOrder: vi.fn(),
}));

const order: Order = {
  id: 'order-1', status: 'ORDER_STATUS_RESERVED', lines: [{ sku: '<b>SKU-1</b>', quantity: 2 }],
};

async function start(path: string) {
  history.replaceState(null, '', path);
  await import('./main.js');
}

function button(label: string) {
  return [...document.querySelectorAll('button')].find(({ textContent }) => textContent === label);
}

beforeEach(() => {
  vi.resetModules();
  vi.resetAllMocks();
  document.body.innerHTML = '<div id="app"></div>';
  vi.mocked(listOrders).mockResolvedValue({ items: [], nextPageToken: undefined });
  vi.mocked(listInventory).mockResolvedValue({ items: [], nextPageToken: undefined });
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
  expect(payOrder).toHaveBeenCalledWith('order-1');
});
