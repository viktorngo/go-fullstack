import typescriptParser from '@typescript-eslint/parser';
import vueParser from 'vue-eslint-parser';

const useAdapter = 'Do not call the network directly from SPA code. Add an API client module and allow it in web/.lint/eslint.config.mjs.';
const httpPackages = String.raw`^(?:axios|cross-fetch|got|ky|node-fetch|ofetch|superagent|undici|wretch|(?:node:)?https?)(?:\x2F|$)`;
const httpImport = { regex: httpPackages, message: useAdapter };

export default [
  { ignores: ['web/**/dist/', 'web/.lint/'] },
  {
    files: ['web/**/*.{js,cjs,mjs,ts,cts,mts,jsx,tsx,vue}'],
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
        patterns: [httpImport],
      }],
      'no-restricted-syntax': ['error', {
        selector: `ImportExpression[source.value=/${httpPackages}/]`,
        message: useAdapter,
      }, {
        selector: `CallExpression[callee.name="require"][arguments.0.value=/${httpPackages}/]`,
        message: useAdapter,
      }],
    },
  },
  {
    files: ['web/**/*.vue'],
    languageOptions: { parser: vueParser, parserOptions: { parser: typescriptParser } },
  },
];
