import { parseRoute } from '../../order-view.js';
import { renderOrder } from './order-page.js';
import { renderOrders } from './orders-page.js';
import '../../order.css';

const app = document.querySelector<HTMLElement>('#app')!;
const route = parseRoute(location.pathname);
if (route.page === 'order') {
  renderOrder(app, route.id);
} else {
  renderOrders(app);
}
