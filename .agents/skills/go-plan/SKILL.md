---
name: go-plan
description: Turn an agreed Go design or requirements into an implementation plan for work with multiple dependent steps. Skip a separate plan for small understood edits.
---
# Plan a Go change

Read [principles](../../instructions/principles.md) and the design and relevant
source. If the outcome still needs a decision, use go-design first. Existing
requirements, authorization, and project conventions remain binding.

Map affected packages, callers, tests, and configuration using
[semantic navigation](../../references/code-navigation.md) when needed. Create
tasks that each deliver a meaningful, verifiable result. Name real file paths,
dependencies, intended behavior, checks, and expected results. Fold setup into the
task that needs it rather than inventing separate scaffolding milestones.

Include regression/test-first steps for meaningful logic and failures, using
[testing guidance](../../references/testing.md). Choose review and final
verification proportionate to risk. Include environment requirements and explicitly
unrun live checks. Do not imply model evals or external services are offline tests.

For a multi-step feature, link the written spec and save an ordered checkbox
plan before product edits, following [feature execution](../../references/feature-execution.md).
Give each task ordered implementation steps, a verification command or concrete
check with its expected outcome, and a commit boundary. Record the execution mode
when known. Use an adequate existing plan and bring any missing task details up
to date. Report the path in the user's language.

Done when another engineer could execute each task and judge its outcome. Honor
plan-only requests. Once execution is authorized, continue through routine tasks
without repeated permission questions. Use go-change for implementation and
go-verify for final evidence.
