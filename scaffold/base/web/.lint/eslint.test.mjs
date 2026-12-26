import { deepEqual } from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { ESLint } from 'eslint';

const eslint = new ESLint({
  cwd: fileURLToPath(new URL('../..', import.meta.url)),
  overrideConfigFile: 'web/.lint/eslint.config.mjs',
});

const cases = [
  ['web/src/main.ts', 'fetch("/v1/items/list")', 'no-restricted-globals'],
  ['web/src/main.tsx', 'const app = <button onClick={() => window.fetch("/v1/items/list")} />', 'no-restricted-globals'],
  ['web/src/App.vue', '<script setup lang="ts">globalThis.fetch("/v1/items/list")</script>', 'no-restricted-globals'],
  ['web/src/main.ts', 'new XMLHttpRequest()', 'no-restricted-globals'],
  ['web/src/main.ts', 'import axios from "axios"', 'no-restricted-imports'],
  ['web/src/main.ts', 'import("axios")', 'no-restricted-syntax'],
  ['web/src/main.ts', 'require("ky")', 'no-restricted-syntax'],
  ['web/src/main.ts', 'import { listItems } from "./api/generated/index.js"', 'no-restricted-imports'],
  ['web/src/pages/items.ts', 'import { client } from "../api/generated/client.gen.js"', 'no-restricted-imports'],
  ['web/src/pages/items.ts', 'import("../api/generated/index.js")', 'no-restricted-syntax'],
  ['web/src/pages/items.ts', 'import { listItems } from "../api/items.js"'],
  ['web/src/api/items.ts', 'import { listItems } from "./generated/index.js"'],
  ['web/src/api/items.ts', 'fetch("/v1/items/list")'],
];

test('frontend requests go through an adapter', async () => {
  for (const [filePath, code, rule] of cases) {
    const [result] = await eslint.lintText(code, { filePath });
    deepEqual(result.messages.map(({ ruleId }) => ruleId), rule ? [rule] : [], code);
  }
});
