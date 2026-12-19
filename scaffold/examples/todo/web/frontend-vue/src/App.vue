<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { createTodo, listTodos, type Todo } from '../../todos.js';
import { readPage } from '../../list-page.js';

const todos = ref<Todo[]>([]);
const nextPageToken = ref<string>();
const title = ref('');
const status = ref('Loading todos…');
const busy = ref(true);

async function loadTodos(success = '', pageToken?: string) {
  busy.value = true;
  try {
    const page = await readPage(listTodos, pageToken);
    todos.value = pageToken ? [...todos.value, ...page.items] : page.items;
    nextPageToken.value = page.nextPageToken;
    status.value = success || (todos.value.length ? '' : 'No todos yet.');
  } catch {
    status.value = 'Could not load todos. Check that the REST API is running.';
  } finally {
    busy.value = false;
  }
}

onMounted(() => { void loadTodos(); });

async function submit() {
  const value = title.value.trim();
  if (!value || busy.value) return;

  busy.value = true;
  try {
    await createTodo(value);
    title.value = '';
    await loadTodos('Todo added.');
  } catch {
    status.value = 'Could not add the todo. Check that the REST API is running.';
    busy.value = false;
  }
}
</script>

<template>
  <main>
    <h1>Todos</h1>
    <form @submit.prevent="submit">
      <label for="title">New todo</label>
      <div class="field">
        <input id="title" v-model="title" name="title" required>
        <button :disabled="busy">Add todo</button>
      </div>
    </form>
    <p role="status">{{ status }}</p>
    <ul>
      <li v-for="todo in todos" :key="todo.id">{{ todo.completed ? '✓ ' : '' }}{{ todo.title }}</li>
    </ul>
    <button v-if="nextPageToken" type="button" :disabled="busy" @click="loadTodos('', nextPageToken)">Load more</button>
  </main>
</template>
