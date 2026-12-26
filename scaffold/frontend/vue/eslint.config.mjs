import typescriptParser from '@typescript-eslint/parser';
import vueParser from 'vue-eslint-parser';

const useAdapter = 'Call the API through a module in src/api/.';
const httpPackages = String.raw`^(?:axios|cross-fetch|got|ky|node-fetch|ofetch|superagent|undici|wretch|(?:node:)?https?)(?:\x2F|$)`;
const sdkPath = String.raw`(?:^|\x2F)api\x2Fgenerated(?:\x2F|$)`;
const restrictedModule = `${httpPackages}|${sdkPath}`;

export default [
  // Inline comments in the generated SDK would count as warnings.
  { ignores: ['dist/', 'src/api/generated/'] },
  {
    files: ['src/**/*.{js,cjs,mjs,ts,cts,mts,jsx,tsx,vue}'],
    linterOptions: { noInlineConfig: true },
    languageOptions: {
      parser: typescriptParser,
      globals: { self: 'readonly', window: 'readonly' },
    },
    rules: {
      'no-restricted-globals': ['error', {
        globals: ['fetch', 'XMLHttpRequest', 'EventSource', 'WebSocket'].map((name) => ({
          name,
          message: useAdapter,
        })),
        checkGlobalObject: true,
      }],
      'no-restricted-imports': ['error', {
        patterns: [{ regex: restrictedModule, message: useAdapter }],
      }],
      'no-restricted-syntax': ['error', {
        selector: `ImportExpression[source.value=/${restrictedModule}/]`,
        message: useAdapter,
      }, {
        selector: `CallExpression[callee.name="require"][arguments.0.value=/${restrictedModule}/]`,
        message: useAdapter,
      }],
    },
  },
  // Vue files need their own parser, which reads their scripts as TypeScript.
  {
    files: ['**/*.vue'],
    languageOptions: { parser: vueParser, parserOptions: { parser: typescriptParser } },
  },
  {
    // The one place that calls the network and imports the generated SDK.
    files: ['src/api/**'],
    rules: {
      'no-restricted-globals': 'off',
      'no-restricted-imports': 'off',
      'no-restricted-syntax': 'off',
    },
  },
];
