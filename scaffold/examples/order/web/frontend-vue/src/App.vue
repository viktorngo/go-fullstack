<script setup lang="ts">
import { parseRoute } from '../../order-view.js';
import OrderPage from './OrderPage.vue';
import OrdersPage from './OrdersPage.vue';

const route = parseRoute(location.pathname);
</script>

<template>
  <OrderPage v-if="route.page === 'order'" :id="route.id" />
  <OrdersPage v-else />
</template>
