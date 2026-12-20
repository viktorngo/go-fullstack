import { parseRoute } from '../../order-view.js';
import { renderOrder } from './order-page.js';
import { renderOrders } from './orders-page.js';
import '../../order.css';

const app = document.querySelector<HTMLElement>('#app')!;
const route = parseRoute(location.pathname);
if (route.page === 'order') {
  const stop = renderOrder(app, route.id);
  addEventListener('pagehide', stop);
} else {
  renderOrders(app);
}
