import { cancelOrder, getOrder, payOrder, type Order } from '../api/orders.js';
import {
  canCancel, canPay, errorMessage, formatMoney, isTerminal, latestOrder, lifecycle, lineAmount,
  keepWatching, orderSummary, sandboxReference, shortId, watchOrder,
} from '../lib/order-view.js';
import { cell } from './cell.js';

/** renderOrder shows one order and polls it while the page is shown until it is final; it returns the stop function. */
export function renderOrder(app: HTMLElement, id: string): () => void {
  app.innerHTML = `
  <main>
    <p><a href="/">← All orders</a></p>
    <h1>Order <span id="order-id"></span></h1>
    <p role="status" id="detail-status">Loading order…</p>
    <p role="alert" class="error" id="detail-error"></p>
    <div id="detail" hidden>
      <p aria-live="polite" aria-atomic="true">Status: <strong id="summary"></strong></p>
      <ol class="lifecycle" aria-label="Order progress"></ol>
      <table>
        <thead><tr><th scope="col">SKU</th><th scope="col" class="num">Quantity</th><th scope="col" class="num">Unit price</th><th scope="col" class="num">Amount</th></tr></thead>
        <tbody></tbody>
        <tfoot><tr><th scope="row" colspan="3">Total</th><td class="num" id="total"></td></tr></tfoot>
      </table>
      <div class="actions">
        <button type="button" id="pay" disabled>Pay</button>
        <button type="button" class="secondary" id="cancel" disabled>Cancel order</button>
      </div>
    </div>
  </main>`;

  app.querySelector('#order-id')!.textContent = shortId(id);
  const status = app.querySelector<HTMLElement>('#detail-status')!;
  const alert = app.querySelector<HTMLElement>('#detail-error')!;
  const detail = app.querySelector<HTMLElement>('#detail')!;
  const summary = app.querySelector<HTMLElement>('#summary')!;
  const steps = app.querySelector<HTMLOListElement>('ol.lifecycle')!;
  const lines = app.querySelector<HTMLTableSectionElement>('tbody')!;
  const total = app.querySelector<HTMLElement>('#total')!;
  const pay = app.querySelector<HTMLButtonElement>('#pay')!;
  const cancel = app.querySelector<HTMLButtonElement>('#cancel')!;
  let order: Order | undefined;
  let busy = false;

  function show(next: Order) {
    order = latestOrder(order, next);
    detail.hidden = false;
    // Rewriting the same text would make screen readers announce it on every poll.
    const text = orderSummary(order);
    if (summary.textContent !== text) summary.textContent = text;
    summary.className = order.status === 'ORDER_STATUS_CANCELLED' ? 'cancelled' : '';
    steps.replaceChildren(...lifecycle(order.status).map(({ label, state }) => {
      const step = document.createElement('li');
      step.textContent = label;
      if (state === 'done') step.className = 'done';
      if (state === 'current') step.setAttribute('aria-current', 'step');
      return step;
    }));
    lines.replaceChildren(...(order.lines ?? []).map((line) => {
      const row = document.createElement('tr');
      row.append(cell(line.sku ?? ''), cell(String(line.quantity ?? 0), 'num'),
        cell(formatMoney(line.unitPrice), 'num'), cell(formatMoney(lineAmount(line)), 'num'));
      return row;
    }));
    total.textContent = formatMoney(order.total);
    pay.disabled = busy || !canPay(order.status);
    cancel.disabled = busy || !canCancel(order.status);
    status.textContent = isTerminal(order.status) ? 'This is the final status.' : 'Checking for updates every few seconds…';
  }

  async function act(action: (id: string) => Promise<Order>) {
    if (busy) return;
    busy = true;
    pay.disabled = cancel.disabled = true;
    alert.textContent = '';
    try {
      const next = await action(id);
      busy = false;
      show(next);
    } catch (error) {
      busy = false;
      alert.textContent = errorMessage(error);
      if (order) show(order);
    }
  }

  pay.addEventListener('click', () => {
    const reference = order && sandboxReference(order);
    if (reference) void act((id) => payOrder(id, reference));
  });
  cancel.addEventListener('click', () => void act(cancelOrder));

  return keepWatching(window, () => watchOrder(() => getOrder(id), show, (error) => {
    status.textContent = `Could not load the order. ${errorMessage(error)}`;
  }));
}
