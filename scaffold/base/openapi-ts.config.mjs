export default {
  input: 'internal/openapi/openapi.yaml',
  output: { path: 'web/src/api/generated', importFileExtension: '.js' },
  plugins: [
    '@hey-api/typescript',
    { name: '@hey-api/client-fetch', runtimeConfigPath: './web/src/api/config.js' },
    '@hey-api/sdk',
  ],
};
