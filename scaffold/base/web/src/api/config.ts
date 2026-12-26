// createClientConfig sets up the generated SDK client: Kratos serves protobuf
// JSON field names and values through this codec. It is generic, not typed
// with the SDK's own types, so it also compiles before the SDK is generated.
export const createClientConfig = <T extends object>(config?: T) => ({
  ...config,
  baseUrl: '',
  headers: { Accept: 'application/protojson' },
  parseAs: 'json' as const,
  fetch: (input: RequestInfo | URL, init?: RequestInit) => {
    if (input instanceof Request && input.headers.get('Content-Type') === 'application/json') {
      input.headers.set('Content-Type', 'application/protojson');
    }
    return globalThis.fetch(input, init);
  },
});
