export default {
  input: 'internal/openapi/openapi.yaml',
  output: { path: 'clients/typescript/generated', importFileExtension: '.js' },
  parser: {
    filters: {
      operations: { exclude: ['GET /v1/todos/watch', 'GET /v1/todos/sync'] },
    },
  },
  plugins: [
    '@hey-api/typescript',
    { name: '@hey-api/client-fetch', runtimeConfigPath: './clients/typescript/config.js' },
    '@hey-api/sdk',
  ],
};
