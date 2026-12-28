import { useEffect, useState } from 'react';
import { cancelOrder, getOrder, payOrder, type Order } from '../api/orders.js';
import {
  canCancel, canPay, errorMessage, formatMoney, isTerminal, latestOrder, lifecycle, lineAmount,
  keepWatching, orderSummary, sandboxReference, shortId, watchOrder,
} from '../lib/order-view.js';

export function OrderPage({ id }: { id: string }) {
  const [order, setOrder] = useState<Order>();
  const [status, setStatus] = useState('Loading order…');
  const [alert, setAlert] = useState('');
  const [busy, setBusy] = useState(false);

  // Poll while the page is shown until the order is final; the cleanup stops polling on unmount.
  useEffect(() => keepWatching(window, () => watchOrder(
    () => getOrder(id),
    (next) => {
      setOrder((current) => latestOrder(current, next));
      setStatus('');
    },
    (error) => setStatus(`Could not load the order. ${errorMessage(error)}`),
  )), [id]);

  async function act(action: (id: string) => Promise<Order>) {
    if (busy) return;
    setBusy(true);
    setAlert('');
    try {
      const next = await action(id);
      setOrder((current) => latestOrder(current, next));
    } catch (error) {
      setAlert(errorMessage(error));
    } finally {
      setBusy(false);
    }
  }

  const progress = order && (isTerminal(order.status) ? 'This is the final status.' : 'Checking for updates every few seconds…');
  return (
    <main>
      <p><a href="/">← All orders</a></p>
      <h1>Order {shortId(id)}</h1>
      <p role="status">{status || progress}</p>
      <p role="alert" className="error">{alert}</p>
      {order && (
        <>
          <p aria-live="polite" aria-atomic="true">Status: <strong className={order.status === 'ORDER_STATUS_CANCELLED' ? 'cancelled' : ''}>{orderSummary(order)}</strong></p>
          <ol className="lifecycle" aria-label="Order progress">
            {lifecycle(order.status).map(({ label, state }) => (
              <li key={label} className={state === 'done' ? 'done' : undefined} aria-current={state === 'current' ? 'step' : undefined}>{label}</li>
            ))}
          </ol>
          <table>
            <thead><tr><th scope="col">SKU</th><th scope="col" className="num">Quantity</th><th scope="col" className="num">Unit price</th><th scope="col" className="num">Amount</th></tr></thead>
            <tbody>
              {(order.lines ?? []).map((line) => (
                <tr key={line.sku}>
                  <td>{line.sku}</td>
                  <td className="num">{line.quantity ?? 0}</td>
                  <td className="num">{formatMoney(line.unitPrice)}</td>
                  <td className="num">{formatMoney(lineAmount(line))}</td>
                </tr>
              ))}
            </tbody>
            <tfoot><tr><th scope="row" colSpan={3}>Total</th><td className="num">{formatMoney(order.total)}</td></tr></tfoot>
          </table>
          <div className="actions">
            <button type="button" disabled={busy || !canPay(order.status)} onClick={() => void act((id) => payOrder(id, sandboxReference(order)))}>Pay</button>
            <button type="button" className="secondary" disabled={busy || !canCancel(order.status)} onClick={() => void act(cancelOrder)}>Cancel order</button>
          </div>
        </>
      )}
    </main>
  );
}
