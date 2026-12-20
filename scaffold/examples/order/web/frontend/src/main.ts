import { createTodo, listTodos } from '../../todos.js';
import { readPage } from '../../list-page.js';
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
    <button id="load-more" type="button" hidden>Load more</button>
  </main>`;

const form = document.querySelector('form')!;
const input = document.querySelector<HTMLInputElement>('#title')!;
const status = document.querySelector('[role="status"]')!;
const list = document.querySelector('ul')!;
const button = form.querySelector('button')!;
const more = document.querySelector<HTMLButtonElement>('#load-more')!;
let nextPageToken: string | undefined;

function setBusy(busy: boolean) {
  button.disabled = busy;
  more.disabled = busy;
}

async function loadTodos(success = '', pageToken?: string) {
  setBusy(true);
  try {
    const page = await readPage(listTodos, pageToken);
    const items = page.items.map(({ title, completed }) => {
      const item = document.createElement('li');
      item.textContent = (completed ? '✓ ' : '') + (title ?? '');
      return item;
    });
    if (pageToken) {
      list.append(...items);
    } else {
      list.replaceChildren(...items);
    }
    nextPageToken = page.nextPageToken;
    more.hidden = !nextPageToken;
    status.textContent = success || (list.children.length ? '' : 'No todos yet.');
  } catch {
    status.textContent = 'Could not load todos. Check that the REST API is running.';
  } finally {
    setBusy(false);
  }
}

more.addEventListener('click', () => {
  if (nextPageToken && !more.disabled) void loadTodos('', nextPageToken);
});

form.addEventListener('submit', async (event) => {
  event.preventDefault();
  const title = input.value.trim();
  if (!title || button.disabled) return;

  setBusy(true);
  try {
    await createTodo(title);
    form.reset();
    await loadTodos('Todo added.');
  } catch {
    status.textContent = 'Could not add the todo. Check that the REST API is running.';
    setBusy(false);
  }
});

void loadTodos();
