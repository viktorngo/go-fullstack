import { parseRoute } from './lib/order-view.js';
import { renderOrder } from './pages/order-page.js';
import { renderOrders } from './pages/orders-page.js';
import './order.css';

const app = document.querySelector<HTMLElement>('#app')!;
const route = parseRoute(location.pathname);
if (route.page === 'order') {
  renderOrder(app, route.id);
} else {
  renderOrders(app);
}
