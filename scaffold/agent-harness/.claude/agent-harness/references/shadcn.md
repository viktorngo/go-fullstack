# shadcn

The UI library for `web/` when the user names none. `frontend-react` uses
[shadcn/ui](https://ui.shadcn.com) and `frontend-vue` uses
[shadcn-vue](https://www.shadcn-vue.com). Both copy component source into the
app, so the components are project code: commit them. The packages they need are
accepted dependencies of a frontend.

## Which UI to use

Take the first row that matches.

| Situation | Use |
|---|---|
| The user, the approved spec or "Project rules" in `CLAUDE.md` names a library or asks for none | What they named |
| `web/package.json` already has another component library | That library; do not mix two |
| `web/components.json` exists | Its shadcn setup; go to [Add components](#add-components) |
| The component is `frontend-react` or `frontend-vue` | shadcn; [set it up](#set-up) first, also when the app has handwritten CSS |
| The component is `frontend-vanilla` (plain TypeScript) | Its own markup and CSS. Tell the user that shadcn needs `frontend-react` or `frontend-vue` |

Leave existing screens on their current styles unless the task covers them.

## Set up

Once per project. Run steps 1 to 5 in `web/`.

1. Install Tailwind CSS:

   ```bash
   npm ci
   npm install -E tailwindcss@4.3.5 @tailwindcss/vite@4.3.5
   ```

2. Create `src/index.css` with the line `@import "tailwindcss";`, and import it
   first in `src/main.tsx` or `src/main.ts`: `import './index.css';`.

3. Add the `@` alias to `compilerOptions` in `tsconfig.json`:

   ```json
   "paths": { "@/*": ["./src/*"] }
   ```

4. Add Tailwind and the same alias to the existing `vite.config.ts`. Keep its
   `server` proxy and `test` settings:

   ```ts
   import { fileURLToPath } from 'node:url';
   import tailwindcss from '@tailwindcss/vite';

   // Inside defineConfig; frontend-vue has vue() instead of react().
     plugins: [react(), tailwindcss()],
     resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
   ```

5. Initialize. The CLI writes `components.json`, `src/lib/utils.ts` and the
   theme in `src/index.css`:

   ```bash
   npx --yes shadcn@4.24.1 init -y -b radix -p nova   # frontend-react
   npx --yes shadcn-vue@2.9.0 init -y -d              # frontend-vue
   ```

6. CSS outside a cascade layer overrides Tailwind's utilities. Move the rules
   the app still needs, from the `<style>` in `index.html` and from the
   stylesheets `src/main.ts(x)` imports other than `index.css`, into
   `@layer base` in `src/index.css`, and delete the rest. Tailwind also resets
   the browser's default styles for the whole app: look at existing screens in a
   browser and fix what changed.

7. From the project root, run `make lint-frontend test-frontend frontend`, then
   `docker compose build frontend`: the dependencies changed.

## Add components

Add only the components the screen uses, in `web/`, then import them from
`@/components/ui/<name>`:

```bash
npx --yes shadcn@4.24.1 add -y button input table       # frontend-react
npx --yes shadcn-vue@2.9.0 add -y button input table    # frontend-vue
```

- Look for a shadcn component before writing one: `alert-dialog` to confirm a
  destructive action, `dialog`, `table`, `field` and `input` for forms.
- Style with the theme's tokens, such as `bg-primary` and
  `text-muted-foreground`. Set brand colors in the variables of `src/index.css`,
  not in each screen.
- Keep API calls out of `components/ui`.
