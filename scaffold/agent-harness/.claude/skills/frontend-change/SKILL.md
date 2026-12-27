---
name: frontend-change
description: Implement or fix the frontend in web/ of a project using this boilerplate. Use for UI, interaction, styling, frontend state, or consuming an existing API. Use brainstorm for a new screen, feature or API contract change, and project-change for server-side edits.
---

# Implement a frontend change

Read the project instructions and acceptance criteria. The frontend is one Vite
app in `web/`, managed with npm. The installed components in the session context
name its framework: `frontend-react`, `frontend-vue` or `frontend-vanilla`
(plain TypeScript). Read the available checks from its scripts and CI. Trace the
affected route, component, styles, and API calls before editing. If the change
touches a shared module, component, or stylesheet, find its consumers.

## Implement the change

- When the user names no UI library, build UI with shadcn. Before the first UI
  edit, read [shadcn](../../agent-harness/references/shadcn.md): it says which
  library applies to this app and how to set shadcn up. State the choice in one
  line to the user.
- Reuse the application's components, styles, and state patterns.
- Call the API only from modules in `web/src/api/`. Code elsewhere may not use
  `fetch` and the like or import the SDK; `make lint-frontend` rejects it. With
  `rest`, the SDK is generated into `web/src/api/generated/`; never edit it.
  Keep presentation and interaction state in the UI, request and response mapping
  at the API boundary, and business rules with their backend owner. Preserve the
  API's update semantics and error handling.
- If the task needs a new or changed API contract that no approved spec covers,
  use [brainstorm](../brainstorm/SKILL.md) first. Change the contract at its
  proto source. With `rest`, regenerate the SDK with `make client-ts` and update
  affected consumers. Use the generated client types at the API boundary.
- For an affected form or write action, cover pending, success, and error states.
  Guard against duplicate submissions where they matter and preserve input when
  a failed request can be retried. After a version conflict (409), load the
  current resource and show what changed next to the kept input; the user decides
  before the next save, which sends the new version. Keep controls labeled and
  usable by keyboard.

## Verify the result

- Add a test beside the changed code for new behavior, including the error
  state, and see it fail first.
- Run `make lint-frontend test-frontend frontend`: lint, tests, then type check
  and build.
- Run `docker compose build frontend` when the dependencies change or `web/`
  starts to import a file outside itself. The image contains only what the
  `Dockerfile` copies, so a local build can pass while the image fails.
- For visible or interactive changes, exercise the changed flow in a browser
  using the project's test setup or a local runtime. Include the error path when
  applicable. Check keyboard and focus behavior for changed controls and a
  narrow viewport when layout is affected.
- Report the flows checked, the commands and results, and any missing
  browser or backend verification in the user's language.
