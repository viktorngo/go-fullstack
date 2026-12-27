import { createOrder, listInventory, listOrders, type InventoryItem, type OrderStatus } from '../api/orders.js';
import {
  checkLines, emptyOrdersText, errorMessage, formatMoney, formatTime, maxQuantity, onRestore, orderPath, orderSummary, shortId, statuses,
} from '../lib/order-view.js';
import { cell } from './cell.js';

export function renderOrders(app: HTMLElement) {
  app.innerHTML = `
  <main>
    <h1>Orders</h1>
    <section aria-labelledby="new-order">
      <h2 id="new-order">New order</h2>
      <form id="order-form">
        <div id="lines"></div>
        <datalist id="skus"></datalist>
        <div class="actions">
          <button type="button" class="secondary" id="add-line">Add line</button>
          <button id="place">Place order</button>
        </div>
        <p role="alert" class="error" id="form-error"></p>
      </form>
    </section>
    <section aria-labelledby="your-orders">
      <h2 id="your-orders">Your orders</h2>
      <label>Status
        <select id="status-filter">
          <option value="">All</option>
          ${statuses.map(({ value, label }) => `<option value="${value}">${label}</option>`).join('')}
        </select>
      </label>
      <p role="status" id="orders-status">Loading orders…</p>
      <table id="orders" hidden>
        <thead><tr><th scope="col">Order</th><th scope="col">Status</th><th scope="col" class="num">Total</th><th scope="col">Placed</th></tr></thead>
        <tbody></tbody>
      </table>
      <button type="button" id="more-orders" hidden>Load more orders</button>
    </section>
    <section aria-labelledby="inventory">
      <h2 id="inventory">Inventory</h2>
      <p role="status" id="inventory-status">Loading inventory…</p>
      <table id="items" hidden>
        <thead><tr><th scope="col">SKU</th><th scope="col" class="num">Unit price</th><th scope="col" class="num">On hand</th><th scope="col" class="num">Reserved</th><th scope="col" class="num">Available</th></tr></thead>
        <tbody></tbody>
      </table>
      <button type="button" id="more-items" hidden>Load more items</button>
    </section>
  </main>`;

  const form = app.querySelector<HTMLFormElement>('#order-form')!;
  const lines = app.querySelector<HTMLElement>('#lines')!;
  const skus = app.querySelector<HTMLDataListElement>('#skus')!;
  const place = app.querySelector<HTMLButtonElement>('#place')!;
  const formError = app.querySelector<HTMLElement>('#form-error')!;
  const filter = app.querySelector<HTMLSelectElement>('#status-filter')!;
  const ordersStatus = app.querySelector<HTMLElement>('#orders-status')!;
  const ordersTable = app.querySelector<HTMLTableElement>('#orders')!;
  const moreOrders = app.querySelector<HTMLButtonElement>('#more-orders')!;
  const itemsStatus = app.querySelector<HTMLElement>('#inventory-status')!;
  const itemsTable = app.querySelector<HTMLTableElement>('#items')!;
  const moreItems = app.querySelector<HTMLButtonElement>('#more-items')!;
  let ordersToken: string | undefined;
  let itemsToken: string | undefined;
  let ordersRequest = 0;

  // Number the Remove buttons by position and keep the last line.
  function updateRemoveButtons() {
    const buttons = [...lines.querySelectorAll<HTMLButtonElement>('button')];
    buttons.forEach((button, i) => {
      button.setAttribute('aria-label', `Remove line ${i + 1}`);
      button.disabled = buttons.length === 1;
    });
  }

  function addLine() {
    const row = document.createElement('div');
    row.className = 'field';
    row.innerHTML = `
      <label>SKU <input name="sku" list="skus" required autocomplete="off"></label>
      <label>Quantity <input name="quantity" type="number" min="1" max="${maxQuantity}" step="1" value="1" required></label>
      <button type="button" class="secondary">Remove</button>`;
    row.querySelector('button')!.addEventListener('click', () => {
      if (lines.children.length > 1) row.remove();
      updateRemoveButtons();
    });
    lines.append(row);
    updateRemoveButtons();
  }

  async function loadOrders(pageToken?: string) {
    const request = ++ordersRequest;
    const status = (filter.value || undefined) as OrderStatus | undefined;
    moreOrders.disabled = true;
    if (!pageToken) ordersStatus.textContent = 'Loading orders…';
    try {
      const page = await listOrders(status, pageToken);
      if (request !== ordersRequest) return;
      const rows = page.items.map((order) => {
        const row = document.createElement('tr');
        const link = document.createElement('a');
        link.href = orderPath(order.id ?? '');
        link.textContent = `Order ${shortId(order.id)}`;
        const first = document.createElement('td');
        first.append(link);
        row.append(first, cell(orderSummary(order)), cell(formatMoney(order.total), 'num'), cell(formatTime(order.createdAt)));
        return row;
      });
      const body = ordersTable.tBodies[0];
      if (pageToken) body.append(...rows);
      else body.replaceChildren(...rows);
      ordersToken = page.nextPageToken;
      moreOrders.hidden = !ordersToken;
      ordersTable.hidden = body.children.length === 0;
      ordersStatus.textContent = body.children.length ? '' : emptyOrdersText(status);
    } catch (error) {
      if (request === ordersRequest) ordersStatus.textContent = `Could not load orders. ${errorMessage(error)}`;
    } finally {
      if (request === ordersRequest) moreOrders.disabled = false;
    }
  }

  function itemRow(item: InventoryItem) {
    const row = document.createElement('tr');
    row.append(
      cell(item.sku ?? ''), cell(formatMoney(item.unitPrice), 'num'), cell(String(item.onHand ?? 0), 'num'),
      cell(String(item.reserved ?? 0), 'num'), cell(String(item.available ?? 0), 'num'),
    );
    return row;
  }

  async function loadItems(pageToken?: string) {
    moreItems.disabled = true;
    try {
      const page = await listInventory(pageToken);
      const body = itemsTable.tBodies[0];
      body.append(...page.items.map(itemRow));
      skus.append(...page.items.map(({ sku }) => new Option(sku, sku)));
      itemsToken = page.nextPageToken;
      moreItems.hidden = !itemsToken;
      itemsTable.hidden = body.children.length === 0;
      itemsStatus.textContent = body.children.length ? '' : 'No stock yet. Add some with AdjustStock (see README.md).';
    } catch (error) {
      itemsStatus.textContent = `Could not load the inventory. ${errorMessage(error)}`;
    } finally {
      moreItems.disabled = false;
    }
  }

  app.querySelector('#add-line')!.addEventListener('click', addLine);
  filter.addEventListener('change', () => void loadOrders());
  moreOrders.addEventListener('click', () => {
    if (ordersToken && !moreOrders.disabled) void loadOrders(ordersToken);
  });
  moreItems.addEventListener('click', () => {
    if (itemsToken && !moreItems.disabled) void loadItems(itemsToken);
  });

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (place.disabled) return;
    const rows = [...lines.querySelectorAll('.field')];
    const order = rows.map((row) => ({
      sku: row.querySelector<HTMLInputElement>('[name="sku"]')!.value.trim(),
      quantity: Number(row.querySelector<HTMLInputElement>('[name="quantity"]')!.value),
    }));
    const problem = checkLines(order);
    formError.textContent = problem;
    if (problem) return;
    place.disabled = true;
    try {
      const created = await createOrder(order);
      // Until the browser leaves, the button stays disabled: one click, one order.
      onRestore(window, () => {
        place.disabled = false;
        void loadOrders();
      });
      location.assign(orderPath(created.id ?? ''));
    } catch (error) {
      formError.textContent = `Could not place the order. ${errorMessage(error)}`;
      place.disabled = false;
    }
  });

  addLine();
  void loadOrders();
  void loadItems();
}
