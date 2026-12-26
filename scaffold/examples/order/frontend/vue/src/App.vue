<script setup lang="ts">
import { parseRoute } from './lib/order-view.js';
import OrderPage from './pages/OrderPage.vue';
import OrdersPage from './pages/OrdersPage.vue';

const route = parseRoute(location.pathname);
</script>

<template>
  <OrderPage v-if="route.page === 'order'" :id="route.id" />
  <OrdersPage v-else />
</template>
