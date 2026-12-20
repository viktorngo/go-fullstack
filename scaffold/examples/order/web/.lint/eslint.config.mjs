import typescriptParser from '@typescript-eslint/parser';
import vueParser from 'vue-eslint-parser';

const useAdapter = 'Call the generated Order SDK through web/orders.ts.';
const useSdk = 'Import endpoint functions from the generated SDK entry point.';
const sdkPath = String.raw`(?:.*\x2F)?clients\x2Ftypescript(?:\x2F|$)`;
const httpPackages = String.raw`^(?:axios|cross-fetch|got|ky|node-fetch|ofetch|superagent|undici|wretch|(?:node:)?https?)(?:\x2F|$)`;
const httpImport = { regex: httpPackages, message: useAdapter };
const restrictedModule = `${httpPackages}|^${sdkPath}`;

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
        patterns: [httpImport, { regex: `^${sdkPath}`, message: useAdapter }],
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
  {
    files: ['web/**/*.vue'],
    languageOptions: { parser: vueParser, parserOptions: { parser: typescriptParser } },
  },
  {
    files: ['web/orders.ts', 'web/todos.ts'],
    rules: {
      'no-restricted-imports': ['error', {
        patterns: [httpImport, {
          regex: String.raw`^(?!\.\./clients/typescript/generated/index\.js$)${sdkPath}`,
          message: useSdk,
        }],
      }],
    },
  },
];
