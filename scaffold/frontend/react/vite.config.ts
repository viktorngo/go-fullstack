import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    // The dev server sends API calls to the REST server, like the frontend
    // process does. The key is a regular expression: /v1, but not /v1foo.
    proxy: { '^/v1(/|\\?|$)': process.env.FRONTEND_API || 'http://127.0.0.1:8000' },
  },
  test: { dir: 'src', environment: 'jsdom' },
});
