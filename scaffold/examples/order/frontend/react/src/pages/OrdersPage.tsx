import { useEffect, useRef, useState, type FormEvent } from 'react';
import {
  createOrder, listInventory, listOrders, type InventoryItem, type Order, type OrderStatus,
} from '../api/orders.js';
import {
  checkLines, emptyOrdersText, errorMessage, formatMoney, formatTime, maxQuantity, onRestore, orderPath, orderSummary, shortId, statuses,
} from '../lib/order-view.js';

type Line = { key: number; sku: string; quantity: string };

export function OrdersPage() {
  const [orders, setOrders] = useState<Order[]>([]);
  const [ordersToken, setOrdersToken] = useState<string>();
  const [ordersStatus, setOrdersStatus] = useState('Loading orders…');
  const [ordersBusy, setOrdersBusy] = useState(true);
  const [filter, setFilter] = useState<OrderStatus | ''>('');
  const [reloads, setReloads] = useState(0);
  const ordersRequest = useRef(0);

  const [items, setItems] = useState<InventoryItem[]>([]);
  const [itemsToken, setItemsToken] = useState<string>();
  const [itemsStatus, setItemsStatus] = useState('Loading inventory…');
  const [itemsBusy, setItemsBusy] = useState(true);

  const nextKey = useRef(1);
  const [lines, setLines] = useState<Line[]>([{ key: 0, sku: '', quantity: '1' }]);
  const [placing, setPlacing] = useState(false);
  const [formError, setFormError] = useState('');

  async function loadOrders(status: OrderStatus | '', pageToken?: string) {
    const request = ++ordersRequest.current;
    setOrdersBusy(true);
    if (!pageToken) setOrdersStatus('Loading orders…');
    try {
      const page = await listOrders(status || undefined, pageToken);
      if (request !== ordersRequest.current) return;
      setOrders((current) => pageToken ? [...current, ...page.items] : page.items);
      setOrdersToken(page.nextPageToken);
      setOrdersStatus(pageToken || page.items.length ? '' : emptyOrdersText(status));
    } catch (error) {
      if (request === ordersRequest.current) setOrdersStatus(`Could not load orders. ${errorMessage(error)}`);
    } finally {
      if (request === ordersRequest.current) setOrdersBusy(false);
    }
  }

  async function loadItems(pageToken?: string) {
    setItemsBusy(true);
    try {
      const page = await listInventory(pageToken);
      setItems((current) => [...current, ...page.items]);
      setItemsToken(page.nextPageToken);
      setItemsStatus(pageToken || page.items.length ? '' : 'No stock yet. Add some with AdjustStock (see README.md).');
    } catch (error) {
      setItemsStatus(`Could not load the inventory. ${errorMessage(error)}`);
    } finally {
      setItemsBusy(false);
    }
  }

  useEffect(() => { void loadOrders(filter); }, [filter, reloads]);
  useEffect(() => { void loadItems(); }, []);

  function updateLine(key: number, change: Partial<Line>) {
    setLines((current) => current.map((line) => line.key === key ? { ...line, ...change } : line));
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (placing) return;
    const order = lines.map(({ sku, quantity }) => ({ sku: sku.trim(), quantity: Number(quantity) }));
    const problem = checkLines(order);
    setFormError(problem);
    if (problem) return;
    setPlacing(true);
    try {
      const created = await createOrder(order);
      // Until the browser leaves, the button stays disabled: one click, one order.
      onRestore(window, () => {
        setPlacing(false);
        setReloads((current) => current + 1);
      });
      location.assign(orderPath(created.id ?? ''));
    } catch (error) {
      setFormError(`Could not place the order. ${errorMessage(error)}`);
      setPlacing(false);
    }
  }

  return (
    <main>
      <h1>Orders</h1>
      <section aria-labelledby="new-order">
        <h2 id="new-order">New order</h2>
        <form onSubmit={submit}>
          {lines.map((line, i) => (
            <div className="field" key={line.key}>
              <label>SKU <input name="sku" list="skus" required autoComplete="off" value={line.sku}
                onChange={(event) => updateLine(line.key, { sku: event.target.value })} /></label>
              <label>Quantity <input name="quantity" type="number" min={1} max={maxQuantity} step={1} required value={line.quantity}
                onChange={(event) => updateLine(line.key, { quantity: event.target.value })} /></label>
              <button type="button" className="secondary" aria-label={`Remove line ${i + 1}`} disabled={lines.length === 1}
                onClick={() => setLines((current) => current.filter(({ key }) => key !== line.key))}>Remove</button>
            </div>
          ))}
          <datalist id="skus">{items.map(({ sku }) => <option key={sku} value={sku} />)}</datalist>
          <div className="actions">
            <button type="button" className="secondary"
              onClick={() => setLines((current) => [...current, { key: nextKey.current++, sku: '', quantity: '1' }])}>Add line</button>
            <button disabled={placing}>Place order</button>
          </div>
          <p role="alert" className="error">{formError}</p>
        </form>
      </section>

      <section aria-labelledby="your-orders">
        <h2 id="your-orders">Your orders</h2>
        <label>Status{' '}
          <select value={filter} onChange={(event) => setFilter(event.target.value as OrderStatus | '')}>
            <option value="">All</option>
            {statuses.map(({ value, label }) => <option key={value} value={value}>{label}</option>)}
          </select>
        </label>
        <p role="status">{ordersStatus}</p>
        {orders.length > 0 && (
          <table>
            <thead><tr><th scope="col">Order</th><th scope="col">Status</th><th scope="col" className="num">Total</th><th scope="col">Placed</th></tr></thead>
            <tbody>
              {orders.map((order) => (
                <tr key={order.id}>
                  <td><a href={orderPath(order.id ?? '')}>Order {shortId(order.id)}</a></td>
                  <td>{orderSummary(order)}</td>
                  <td className="num">{formatMoney(order.total)}</td>
                  <td>{formatTime(order.createdAt)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {ordersToken && <button type="button" disabled={ordersBusy} onClick={() => void loadOrders(filter, ordersToken)}>Load more orders</button>}
      </section>

      <section aria-labelledby="inventory">
        <h2 id="inventory">Inventory</h2>
        <p role="status">{itemsStatus}</p>
        {items.length > 0 && (
          <table>
            <thead><tr><th scope="col">SKU</th><th scope="col" className="num">Unit price</th><th scope="col" className="num">On hand</th><th scope="col" className="num">Reserved</th><th scope="col" className="num">Available</th></tr></thead>
            <tbody>
              {items.map((item) => (
                <tr key={item.sku}>
                  <td>{item.sku}</td>
                  <td className="num">{formatMoney(item.unitPrice)}</td>
                  <td className="num">{item.onHand ?? 0}</td>
                  <td className="num">{item.reserved ?? 0}</td>
                  <td className="num">{item.available ?? 0}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {itemsToken && <button type="button" disabled={itemsBusy} onClick={() => void loadItems(itemsToken)}>Load more items</button>}
      </section>
    </main>
  );
}
