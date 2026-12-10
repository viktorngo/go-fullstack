import { createTodo, listTodos } from '../../todos.js';
import '../../todo.css';

document.querySelector('#app')!.innerHTML = `
  <main>
    <h1>Todos</h1>
    <form>
      <label for="title">New todo</label>
      <div class="field">
        <input id="title" name="title" required>
        <button disabled>Add todo</button>
      </div>
    </form>
    <p role="status">Loading todos…</p>
    <ul></ul>
  </main>`;

const form = document.querySelector('form')!;
const input = document.querySelector<HTMLInputElement>('#title')!;
const status = document.querySelector('[role="status"]')!;
const list = document.querySelector('ul')!;
const button = form.querySelector('button')!;

async function loadTodos(success = '') {
  try {
    const todos = await listTodos();
    list.replaceChildren(...todos.map(({ title, completed }) => {
      const item = document.createElement('li');
      item.textContent = (completed ? '✓ ' : '') + (title ?? '');
      return item;
    }));
    status.textContent = success || (todos.length ? '' : 'No todos yet.');
  } catch {
    status.textContent = 'Could not load todos. Check that the REST API is running.';
  } finally {
    button.disabled = false;
  }
}

form.addEventListener('submit', async (event) => {
  event.preventDefault();
  const title = input.value.trim();
  if (!title || button.disabled) return;

  button.disabled = true;
  try {
    await createTodo(title);
    form.reset();
    await loadTodos('Todo added.');
  } catch {
    status.textContent = 'Could not add the todo. Check that the REST API is running.';
    button.disabled = false;
  }
});

void loadTodos();
