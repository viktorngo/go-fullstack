<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { createOrder, listInventory, listOrders, type InventoryItem, type Order, type OrderStatus } from '../api/orders.js';
import {
  checkLines, emptyOrdersText, errorMessage, formatMoney, formatTime, maxQuantity, onRestore, orderPath, orderSummary, shortId, statuses,
} from '../lib/order-view.js';

const orders = ref<Order[]>([]);
const ordersToken = ref<string>();
const ordersStatus = ref('Loading orders…');
const ordersBusy = ref(true);
const filter = ref<OrderStatus | ''>('');
let ordersRequest = 0;

const items = ref<InventoryItem[]>([]);
const itemsToken = ref<string>();
const itemsStatus = ref('Loading inventory…');
const itemsBusy = ref(true);

let nextKey = 1;
const lines = ref([{ key: 0, sku: '', quantity: 1 }]);
const placing = ref(false);
const formError = ref('');

async function loadOrders(pageToken?: string) {
  const request = ++ordersRequest;
  const status = filter.value || undefined;
  ordersBusy.value = true;
  if (!pageToken) ordersStatus.value = 'Loading orders…';
  try {
    const page = await listOrders(status, pageToken);
    if (request !== ordersRequest) return;
    orders.value = pageToken ? [...orders.value, ...page.items] : page.items;
    ordersToken.value = page.nextPageToken;
    ordersStatus.value = orders.value.length ? '' : emptyOrdersText(status);
  } catch (error) {
    if (request === ordersRequest) ordersStatus.value = `Could not load orders. ${errorMessage(error)}`;
  } finally {
    if (request === ordersRequest) ordersBusy.value = false;
  }
}

async function loadItems(pageToken?: string) {
  itemsBusy.value = true;
  try {
    const page = await listInventory(pageToken);
    items.value = [...items.value, ...page.items];
    itemsToken.value = page.nextPageToken;
    itemsStatus.value = items.value.length ? '' : 'No stock yet. Add some with AdjustStock (see README.md).';
  } catch (error) {
    itemsStatus.value = `Could not load the inventory. ${errorMessage(error)}`;
  } finally {
    itemsBusy.value = false;
  }
}

onMounted(() => {
  void loadOrders();
  void loadItems();
});

function addLine() {
  lines.value.push({ key: nextKey++, sku: '', quantity: 1 });
}

function removeLine(key: number) {
  lines.value = lines.value.filter((line) => line.key !== key);
}

async function submit() {
  if (placing.value) return;
  const order = lines.value.map(({ sku, quantity }) => ({ sku: sku.trim(), quantity: Number(quantity) }));
  const problem = checkLines(order);
  formError.value = problem;
  if (problem) return;
  placing.value = true;
  try {
    const created = await createOrder(order);
    // Until the browser leaves, the button stays disabled: one click, one order.
    onRestore(window, () => {
      placing.value = false;
      void loadOrders();
    });
    location.assign(orderPath(created.id ?? ''));
  } catch (error) {
    formError.value = `Could not place the order. ${errorMessage(error)}`;
    placing.value = false;
  }
}
</script>

<template>
  <main>
    <h1>Orders</h1>
    <section aria-labelledby="new-order">
      <h2 id="new-order">New order</h2>
      <form @submit.prevent="submit">
        <div v-for="(line, i) in lines" :key="line.key" class="field">
          <label>SKU <input v-model="line.sku" name="sku" list="skus" required autocomplete="off"></label>
          <label>Quantity <input v-model.number="line.quantity" name="quantity" type="number" min="1" :max="maxQuantity" step="1" required></label>
          <button type="button" class="secondary" :aria-label="`Remove line ${i + 1}`" :disabled="lines.length === 1" @click="removeLine(line.key)">Remove</button>
        </div>
        <datalist id="skus">
          <option v-for="item in items" :key="item.sku" :value="item.sku" />
        </datalist>
        <div class="actions">
          <button type="button" class="secondary" @click="addLine">Add line</button>
          <button :disabled="placing">Place order</button>
        </div>
        <p role="alert" class="error">{{ formError }}</p>
      </form>
    </section>

    <section aria-labelledby="your-orders">
      <h2 id="your-orders">Your orders</h2>
      <label>Status
        <select v-model="filter" @change="loadOrders()">
          <option value="">All</option>
          <option v-for="{ value, label } in statuses" :key="value" :value="value">{{ label }}</option>
        </select>
      </label>
      <p role="status">{{ ordersStatus }}</p>
      <table v-if="orders.length">
        <thead><tr><th scope="col">Order</th><th scope="col">Status</th><th scope="col" class="num">Total</th><th scope="col">Placed</th></tr></thead>
        <tbody>
          <tr v-for="order in orders" :key="order.id">
            <td><a :href="orderPath(order.id ?? '')">Order {{ shortId(order.id) }}</a></td>
            <td>{{ orderSummary(order) }}</td>
            <td class="num">{{ formatMoney(order.total) }}</td>
            <td>{{ formatTime(order.createdAt) }}</td>
          </tr>
        </tbody>
      </table>
      <button v-if="ordersToken" type="button" :disabled="ordersBusy" @click="loadOrders(ordersToken)">Load more orders</button>
    </section>

    <section aria-labelledby="inventory">
      <h2 id="inventory">Inventory</h2>
      <p role="status">{{ itemsStatus }}</p>
      <table v-if="items.length">
        <thead><tr><th scope="col">SKU</th><th scope="col" class="num">Unit price</th><th scope="col" class="num">On hand</th><th scope="col" class="num">Reserved</th><th scope="col" class="num">Available</th></tr></thead>
        <tbody>
          <tr v-for="item in items" :key="item.sku">
            <td>{{ item.sku }}</td>
            <td class="num">{{ formatMoney(item.unitPrice) }}</td>
            <td class="num">{{ item.onHand ?? 0 }}</td>
            <td class="num">{{ item.reserved ?? 0 }}</td>
            <td class="num">{{ item.available ?? 0 }}</td>
          </tr>
        </tbody>
      </table>
      <button v-if="itemsToken" type="button" :disabled="itemsBusy" @click="loadItems(itemsToken)">Load more items</button>
    </section>
  </main>
</template>
