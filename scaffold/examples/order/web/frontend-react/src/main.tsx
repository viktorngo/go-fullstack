import { createRoot } from 'react-dom/client';
import { parseRoute } from '../../order-view.js';
import { OrderPage } from './OrderPage.js';
import { OrdersPage } from './OrdersPage.js';
import '../../order.css';

function App() {
  const route = parseRoute(location.pathname);
  return route.page === 'order' ? <OrderPage id={route.id} /> : <OrdersPage />;
}

createRoot(document.querySelector('#app')!).render(<App />);
