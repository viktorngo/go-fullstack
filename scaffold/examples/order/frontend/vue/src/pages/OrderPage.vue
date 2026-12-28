<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue';
import { cancelOrder, getOrder, payOrder, type Order } from '../api/orders.js';
import {
  canCancel, canPay, errorMessage, formatMoney, isTerminal, latestOrder, lifecycle, lineAmount,
  keepWatching, orderSummary, sandboxReference, shortId, watchOrder,
} from '../lib/order-view.js';

const props = defineProps<{ id: string }>();
const order = ref<Order>();
const status = ref('Loading order…');
const alert = ref('');
const busy = ref(false);

// Poll while the page is shown until the order is final; stop polling on unmount.
const stop = keepWatching(window, () => watchOrder(
  () => getOrder(props.id),
  (next) => {
    order.value = latestOrder(order.value, next);
    status.value = '';
  },
  (error) => { status.value = `Could not load the order. ${errorMessage(error)}`; },
));
onUnmounted(stop);

const progress = computed(() => order.value && (isTerminal(order.value.status) ? 'This is the final status.' : 'Checking for updates every few seconds…'));

async function act(action: (id: string) => Promise<Order>) {
  if (busy.value) return;
  busy.value = true;
  alert.value = '';
  try {
    order.value = latestOrder(order.value, await action(props.id));
  } catch (error) {
    alert.value = errorMessage(error);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <main>
    <p><a href="/">← All orders</a></p>
    <h1>Order {{ shortId(id) }}</h1>
    <p role="status">{{ status || progress }}</p>
    <p role="alert" class="error">{{ alert }}</p>
    <template v-if="order">
      <p aria-live="polite" aria-atomic="true">Status: <strong :class="{ cancelled: order.status === 'ORDER_STATUS_CANCELLED' }">{{ orderSummary(order) }}</strong></p>
      <ol class="lifecycle" aria-label="Order progress">
        <li v-for="step in lifecycle(order.status)" :key="step.label" :class="{ done: step.state === 'done' }" :aria-current="step.state === 'current' ? 'step' : undefined">{{ step.label }}</li>
      </ol>
      <table>
        <thead><tr><th scope="col">SKU</th><th scope="col" class="num">Quantity</th><th scope="col" class="num">Unit price</th><th scope="col" class="num">Amount</th></tr></thead>
        <tbody>
          <tr v-for="line in order.lines ?? []" :key="line.sku">
            <td>{{ line.sku }}</td>
            <td class="num">{{ line.quantity ?? 0 }}</td>
            <td class="num">{{ formatMoney(line.unitPrice) }}</td>
            <td class="num">{{ formatMoney(lineAmount(line)) }}</td>
          </tr>
        </tbody>
        <tfoot><tr><th scope="row" colspan="3">Total</th><td class="num">{{ formatMoney(order.total) }}</td></tr></tfoot>
      </table>
      <div class="actions">
        <button type="button" :disabled="busy || !canPay(order.status)" @click="act((id) => payOrder(id, sandboxReference(order!)))">Pay</button>
        <button type="button" class="secondary" :disabled="busy || !canCancel(order.status)" @click="act(cancelOrder)">Cancel order</button>
      </div>
    </template>
  </main>
</template>
