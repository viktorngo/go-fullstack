import { deepEqual } from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { ESLint } from 'eslint';

const eslint = new ESLint({
  cwd: fileURLToPath(new URL('../..', import.meta.url)),
  overrideConfigFile: 'web/.lint/eslint.config.mjs',
});

const cases = [
  ['web/frontend-vanilla/src/main.ts', 'fetch("/v1/orders/list")', 'no-restricted-globals'],
  ['web/frontend-react/src/main.tsx', 'const app = <button onClick={() => window.fetch("/v1/orders/list")} />', 'no-restricted-globals'],
  ['web/frontend-vue/src/App.vue', '<script setup lang="ts">globalThis.fetch("/v1/orders/list")</script>', 'no-restricted-globals'],
  ['web/frontend-vanilla/src/main.ts', 'new XMLHttpRequest()', 'no-restricted-globals'],
  ['web/frontend-vanilla/src/main.ts', 'import axios from "axios"', 'no-restricted-imports'],
  ['web/frontend-vanilla/src/main.ts', 'import("axios")', 'no-restricted-syntax'],
  ['web/frontend-vanilla/src/main.ts', 'require("ky")', 'no-restricted-syntax'],
  ['web/frontend-vanilla/src/main.ts', 'import "../../../clients/typescript/generated/index.js"', 'no-restricted-imports'],
  ['web/orders.ts', 'import "../clients/typescript/generated/client.gen.js"', 'no-restricted-imports'],
  ['web/orders.ts', 'import { orderServiceListOrders } from "../clients/typescript/generated/index.js"'],
  ['web/frontend-vanilla/src/main.ts', 'import { listOrders } from "../../orders.js"'],
];

test('frontend requests go through the generated SDK', async () => {
  for (const [filePath, code, rule] of cases) {
    const [result] = await eslint.lintText(code, { filePath });
    deepEqual(result.messages.map(({ ruleId }) => ruleId), rule ? [rule] : [], code);
  }
});
