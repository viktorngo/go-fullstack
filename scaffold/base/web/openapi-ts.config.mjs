export default {
  input: '../openapi.yaml',
  output: { path: 'src/api/generated', importFileExtension: '.js' },
  plugins: [
    '@hey-api/typescript',
    { name: '@hey-api/client-fetch', runtimeConfigPath: './src/api/config.js' },
    '@hey-api/sdk',
  ],
};
