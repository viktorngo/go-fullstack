---
name: frontend-change
description: Implement or fix a frontend in a project using this boilerplate. Use for UI, interaction, styling, frontend state, shared frontend code, or consuming an existing API. Use brainstorm for a new screen, feature or API contract change, and project-change for server-side edits.
---

# Implement a frontend change

Read the project instructions and acceptance criteria. Identify the target
application, framework, package manager, and available checks from the project's
manifests, scripts, and CI. Trace the affected route, component, styles, and
API calls before editing. If the change touches a shared adapter, component, or
stylesheet, find its consumers among the applications installed in the project.

## Implement the change

- When the user names no UI library, build UI with shadcn. Before the first UI
  edit, read [shadcn](../../agent-harness/references/shadcn.md): it says which
  library applies to this app and how to set shadcn up. State the choice in one
  line to the user.
- Reuse the application's components, styles, and state patterns. Keep framework
  details in the owning application and shared behavior in the existing shared
  modules.
- Route API calls through the project's adapter and generated SDK where present.
  Keep presentation and interaction state in the UI, request and response mapping
  at the API boundary, and business rules with their backend owner. Preserve the
  API's update semantics and error handling.
- If the task needs a new or changed API contract that no approved spec covers,
  use [brainstorm](../brainstorm/SKILL.md) first. Change the contract at its
  proto source. Regenerate the client with the project's command and update
  affected consumers. Use the generated client types at the API boundary.
- For an affected form or write action, cover pending, success, and error states.
  Guard against duplicate submissions where they matter and preserve input when
  a failed request can be retried. Keep controls labeled and usable by keyboard.

## Verify the result

- Add a test beside the changed code for new behavior, including the error
  state, and see it fail first.
- Run the project's relevant lint, type checks, tests, and build for the target
  application: `make lint-frontend`, then `npm test` and `npm run build` in its
  directory. When shared code changes, verify the installed applications that
  consume it.
- Run `docker compose build <app>` when an app starts to import a file outside
  its own directory, such as the generated SDK, or when its dependencies change.
  The image contains only what the `Dockerfile` copies, so a local build can
  pass while the image fails.
- For visible or interactive changes, exercise the changed flow in a browser
  using the project's test setup or a local runtime. Include the error path when
  applicable. Check keyboard and focus behavior for changed controls and a
  narrow viewport when layout is affected.
- Report the apps and flows checked, the commands and results, and any missing
  browser or backend verification in the user's language.
