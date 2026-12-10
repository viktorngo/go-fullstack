const form = document.querySelector('#create');
const status = document.querySelector('#status');
const list = document.querySelector('#todos');
const button = form.querySelector('button');

async function loadTodos() {
  try {
    const response = await fetch('/v1/todos/list');
    if (!response.ok) throw new Error();
    const {todos = []} = await response.json();
    list.replaceChildren(...todos.map(({title, completed}) => {
      const item = document.createElement('li');
      item.textContent = completed ? '✓ ' + title : title;
      return item;
    }));
    status.textContent = todos.length ? '' : 'No todos yet.';
    return true;
  } catch {
    status.textContent = 'Could not load todos. Start the REST mode and reload this page.';
    return false;
  }
}

form.addEventListener('submit', async (event) => {
  event.preventDefault();
  const title = form.elements.title.value.trim();
  if (!title) return;
  button.disabled = true;
  try {
    const response = await fetch('/v1/todos/create', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({title}),
    });
    if (!response.ok) throw new Error();
    form.reset();
    if (await loadTodos()) status.textContent = 'Todo added.';
  } catch {
    status.textContent = 'Could not add the todo. Check that the REST mode is running.';
  } finally {
    button.disabled = false;
  }
});

loadTodos();
