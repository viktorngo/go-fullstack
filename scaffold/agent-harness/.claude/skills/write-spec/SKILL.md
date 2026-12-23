---
name: write-spec
description: Write the spec of a feature after the user chose an approach, mapped to the layers of this Kratos project, and get the user's approval before planning.
---
# Write a spec

Outcome: an approved spec in `docs/specs/YYYY-MM-DD-<feature>.md`.

**Before starting**, the user must have chosen an approach. If not, use
[brainstorm](../brainstorm/SKILL.md). If an approved spec already covers the
request, go to [write-plan](../write-plan/SKILL.md).

## 1. Read the structure

- [Layering and domain rules](../../agent-harness/references/kratos-ddd.md):
  which layer owns what.
- [Pattern map](../../agent-harness/references/pattern-map.md): what already
  has a worked example.
- [Add a resource](../../agent-harness/references/add-a-resource.md): when the
  feature adds a resource.

Read the project's code for every layer the feature touches.

## 2. Write

Copy [the template](spec-template.md) and fill in every section, in the user's
language. Keep the headings, the `Status` line and paths as they are.

- The layer table is required. Write "unchanged" (in the user's language) for a
  layer the feature does not touch.
- Put each business rule in `internal/biz`. State what must be atomic.
- Name RPCs, messages, error reasons, usecases and repo methods. Leave out
  function bodies.
- List components that are not installed yet with their
  `go-fullstack add <component>` command.
- Write acceptance criteria someone can check: an input and its result,
  including the error cases.

## 3. Check it yourself

Read the spec as the person who will build it. Fix contradictions, vague words,
missing error cases, rules outside `biz`, and imports that the layer rules
forbid. Leave no placeholder. If a question remains whose answer changes what
gets built, ask it now.

## 4. Ask for approval

Give a summary of at most ten lines: behavior, layers touched, components to
add, what is out of scope, and choices you made yourself. End the turn with one
question that names the file: does the user approve
`docs/specs/YYYY-MM-DD-<feature>.md`?

Do not write a plan, in a file or in chat, or any code while you wait.

## What counts as approval

Only a clear yes to this spec, after you presented it. Choosing an approach,
the original request, silence and an agent's report do not count. "Yes, but
change X" means: change X, and ask again if it alters behavior or scope.

After the yes, set `Status: Approved YYYY-MM-DD`. A later change to behavior or
scope sets it back to `Status: Draft` and needs a new approval.

If the user says to just do it, no spec is required. Follow "When the user says
to just do it" in [brainstorm](../brainstorm/SKILL.md). Never mark a document
approved that the user did not approve.

## Next

After approval, continue in the same turn with
[write-plan](../write-plan/SKILL.md). Stop here if the user asked only for a
spec. Do not commit the spec by itself; it goes into the first task's commit.
