import { useEffect, useState, type FormEvent } from 'react';
import { createRoot } from 'react-dom/client';
import { createTodo, listTodos, type Todo } from '../../todos.js';
import { readPage } from '../../list-page.js';
import '../../todo.css';

function App() {
  const [todos, setTodos] = useState<Todo[]>([]);
  const [nextPageToken, setNextPageToken] = useState<string>();
  const [title, setTitle] = useState('');
  const [status, setStatus] = useState('Loading todos…');
  const [busy, setBusy] = useState(true);

  async function loadTodos(success = '', pageToken?: string) {
    setBusy(true);
    try {
      const page = await readPage(listTodos, pageToken);
      setTodos((current) => pageToken ? [...current, ...page.items] : page.items);
      setNextPageToken(page.nextPageToken);
      setStatus(success || (pageToken || page.items.length ? '' : 'No todos yet.'));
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
      {nextPageToken && <button type="button" disabled={busy} onClick={() => void loadTodos('', nextPageToken)}>Load more</button>}
    </main>
  );
}

createRoot(document.querySelector('#app')!).render(<App />);
