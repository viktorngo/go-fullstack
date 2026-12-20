import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

test('the adapter keeps the SDK page token and filter and can retry a failed next page', async (t) => {
  const dir = mkdtempSync(join(tmpdir(), 'frontend-pagination-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const compiler = fileURLToPath(new URL('./node_modules/typescript/bin/tsc', import.meta.url));
  const adapter = fileURLToPath(new URL('../orders.ts', import.meta.url));
  const paging = fileURLToPath(new URL('../list-page.ts', import.meta.url));
  execFileSync(process.execPath, [
    compiler, adapter, paging, '--outDir', dir, '--module', 'commonjs', '--target', 'es2022',
    '--skipLibCheck', '--strict',
  ], { stdio: 'pipe' });

  const require = createRequire(import.meta.url);
  const { listInventory, listOrders } = require(join(dir, 'web/orders.js'));
  const { readPage } = require(join(dir, 'web/list-page.js'));
  const { client } = require(join(dir, 'clients/typescript/generated/client.gen.js'));
  const requests = [];
  const pageToken = 'offset+20/=';
  const status = 'ORDER_STATUS_RESERVED';
  const firstItems = Array.from({ length: 20 }, (_, i) => ({ id: String(i + 1) }));
  client.setConfig({
    baseUrl: 'http://example.test',
    fetch: async (request) => {
      const url = new URL(request.url);
      assert.equal(url.pathname, '/v1/orders/list');
      assert.equal(url.searchParams.get('filter'), `status = ${status}`);
      assert.equal(url.searchParams.get('orderBy'), 'created_at desc');
      requests.push(url.searchParams.get('pageToken'));
      if (requests.length === 1) return Response.json({ orders: firstItems, nextPageToken: pageToken });
      if (requests.length === 2) return Response.json({ message: 'try again' }, { status: 503 });
      // Kratos emits unpopulated fields: the last page has an empty token.
      return Response.json({ orders: [{ id: '21' }], nextPageToken: '' });
    },
  });

  const list = (token) => listOrders(status, token);
  const first = await readPage(list);
  assert.deepEqual(first, { items: firstItems, nextPageToken: pageToken });
  await assert.rejects(() => readPage(list, first.nextPageToken));
  const last = await readPage(list, first.nextPageToken);
  assert.deepEqual(last, { items: [{ id: '21' }], nextPageToken: undefined });
  assert.deepEqual(requests, [null, pageToken, pageToken]);
  assert.deepEqual(await readPage(async () => firstItems), { items: firstItems });

  const inventory = [];
  client.setConfig({
    fetch: async (request) => {
      const url = new URL(request.url);
      assert.equal(url.pathname, '/v1/inventory-items/list');
      assert.equal(url.searchParams.get('filter'), null);
      inventory.push(url.searchParams.get('pageToken'));
      return Response.json(inventory.length === 1
        ? { inventoryItems: [{ sku: 'SHIRT' }], nextPageToken: 'next' }
        : { inventoryItems: [{ sku: 'SOCKS' }] });
    },
  });
  const items = await readPage(listInventory);
  assert.deepEqual(items, { items: [{ sku: 'SHIRT' }], nextPageToken: 'next' });
  assert.deepEqual(await readPage(listInventory, items.nextPageToken), { items: [{ sku: 'SOCKS' }], nextPageToken: undefined });
  assert.deepEqual(inventory, [null, 'next']);
});
