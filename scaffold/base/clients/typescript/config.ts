import type { CreateClientConfig } from './generated/client.gen.js';

// Kratos serves protobuf JSON field names and values through this codec.
export const createClientConfig: CreateClientConfig = (config) => ({
  ...config,
  baseUrl: '',
  headers: { Accept: 'application/protojson' },
  parseAs: 'json',
  fetch: (input, init) => {
    if (input instanceof Request && input.headers.get('Content-Type') === 'application/json') {
      input.headers.set('Content-Type', 'application/protojson');
    }
    return globalThis.fetch(input, init);
  },
});
