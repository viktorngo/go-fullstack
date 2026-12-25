import { beforeEach, expect, test, vi } from 'vitest';

// Each test starts the application the way index.html does.
beforeEach(() => {
  vi.resetModules();
  document.body.innerHTML = '<div id="app"></div>';
});

test('shows the project name', async () => {
  await import('./main.js');
  await vi.waitFor(() => expect(document.querySelector('h1')?.textContent).toBe("{{SERVICE_NAME}}"));
});
