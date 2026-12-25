---
name: brainstorm
description: Start here for a new feature, API, schema or business behavior, before any code is written. Finds out what the user wants, compares approaches that fit this Kratos project, and lets the user choose one.
---
# Brainstorm a feature

Outcome: the user has chosen an approach. No file has changed. Write to the
user in their language.

**Skip this skill** when the user already chose an approach in this
conversation or an approved spec exists: go to the first missing step. A small
change with a clear solution and no new API, schema or business behavior
belongs in [project-change](../project-change/SKILL.md).

## 1. Look before asking

Read the request, then the code it touches: the proto, the `biz` usecase, the
repo, the wiring. Check the installed components in the session context. For a
flow across several packages, ask project-explorer and wait for its report.
Never ask what the code or the user already answered.

## 2. Ask what is missing

Ask only when the answer changes what gets built. Ask one question per
message, in the user's terms, and give your own suggestion with its reason.
Settle these before comparing approaches:

- who uses the feature, and what they can do afterwards
- the business rules: valid states, limits, who may do what
- what must happen together or not at all
- what is out of scope

Decide technical details yourself and state them. For a feature with screens,
[shadcn](../../agent-harness/references/shadcn.md) says which UI library to use;
do not ask the user to pick one. End the turn after a
question and wait for the answer.

## 3. Present the approaches

Once nothing important is open, present two or three real approaches in one
message. For each, give:

- how it works, in two or three sentences
- which layers and components it touches, including one to add with
  `go-fullstack add <component>`
- what it costs and what it rules out

Recommend one and say why. When only one approach makes sense, present it and
say why the others fail. This may be your first message if the request leaves
nothing open.

End the turn with one question: which approach does the user want?

## What counts as a choice

Only the user's clear choice, made after they saw the approaches. The original
request does not count, however detailed. Neither does an answer to one of
your questions, silence, or an agent's report. If the reply changes the goal,
return to step 2.

Until the plan is approved, do not touch product code, tests, configuration,
generated files or dependencies.

## When the user says to just do it

This applies when the user tells you to skip the questions or the approvals.
It covers the current request only.

1. State the main choices in one short paragraph: approach, layers, what you
   leave out.
2. For a single task, continue with
   [project-change](../project-change/SKILL.md). For several, write a plan
   with [write-plan](../write-plan/SKILL.md), marked `Status: Not reviewed`,
   and run it with [implement-plan](../implement-plan/SKILL.md).
3. Do not stop for approval. Tests, review and checks still apply. Commit only
   if the user asked for it.

## Next

After the user chooses, continue in the same turn with
[write-spec](../write-spec/SKILL.md).
