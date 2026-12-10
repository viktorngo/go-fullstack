import { useEffect, useState, type FormEvent } from 'react';
import { createRoot } from 'react-dom/client';
import { createTodo, listTodos, type Todo } from '../../todos.js';
import '../../todo.css';

function App() {
  const [todos, setTodos] = useState<Todo[]>([]);
  const [title, setTitle] = useState('');
  const [status, setStatus] = useState('Loading todos…');
  const [busy, setBusy] = useState(true);

  async function loadTodos(success = '') {
    try {
      const items = await listTodos();
      setTodos(items);
      setStatus(success || (items.length ? '' : 'No todos yet.'));
    } catch {
      setStatus('Could not load todos. Check that the REST API is running.');
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => { void loadTodos(); }, []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const value = title.trim();
    if (!value || busy) return;

    setBusy(true);
    try {
      await createTodo(value);
      setTitle('');
      await loadTodos('Todo added.');
    } catch {
      setStatus('Could not add the todo. Check that the REST API is running.');
      setBusy(false);
    }
  }

  return (
    <main>
      <h1>Todos</h1>
      <form onSubmit={submit}>
        <label htmlFor="title">New todo</label>
        <div className="field">
          <input id="title" name="title" required value={title} onChange={(event) => setTitle(event.target.value)} />
          <button disabled={busy}>Add todo</button>
        </div>
      </form>
      <p role="status">{status}</p>
      <ul>{todos.map(({ id, title, completed }) => <li key={id}>{completed && '✓ '}{title}</li>)}</ul>
    </main>
  );
}

createRoot(document.querySelector('#app')!).render(<App />);
