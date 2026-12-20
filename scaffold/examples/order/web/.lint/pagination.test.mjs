import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

test('the adapter keeps the SDK page token and can retry a failed next page', async (t) => {
  const dir = mkdtempSync(join(tmpdir(), 'frontend-pagination-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const compiler = fileURLToPath(new URL('./node_modules/typescript/bin/tsc', import.meta.url));
  const adapter = fileURLToPath(new URL('../todos.ts', import.meta.url));
  const paging = fileURLToPath(new URL('../list-page.ts', import.meta.url));
  execFileSync(process.execPath, [
    compiler, adapter, paging, '--outDir', dir, '--module', 'commonjs', '--target', 'es2022',
    '--skipLibCheck', '--strict',
  ], { stdio: 'pipe' });

  const require = createRequire(import.meta.url);
  const { listTodos } = require(join(dir, 'web/todos.js'));
  const { readPage } = require(join(dir, 'web/list-page.js'));
  const { client } = require(join(dir, 'clients/typescript/generated/client.gen.js'));
  const requests = [];
  const pageToken = 'offset+20/=';
  const firstItems = Array.from({ length: 20 }, (_, i) => ({ id: String(i + 1) }));
  client.setConfig({
    baseUrl: 'http://example.test',
    fetch: async (request) => {
      const url = new URL(request.url);
      assert.equal(url.pathname, '/v1/todos/list');
      requests.push(url.searchParams.get('pageToken'));
      if (requests.length === 1) return Response.json({ todos: firstItems, nextPageToken: pageToken });
      if (requests.length === 2) return Response.json({ message: 'try again' }, { status: 503 });
      return Response.json({ todos: [{ id: '21' }] });
    },
  });

  const first = await readPage(listTodos);
  assert.deepEqual(first, { items: firstItems, nextPageToken: pageToken });
  await assert.rejects(() => readPage(listTodos, first.nextPageToken));
  const last = await readPage(listTodos, first.nextPageToken);
  assert.deepEqual(last, { items: [{ id: '21' }], nextPageToken: undefined });
  assert.deepEqual(requests, [null, pageToken, pageToken]);
  assert.deepEqual(await readPage(async () => firstItems), { items: firstItems });
});
