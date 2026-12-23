---
name: project-plan
description: Turn an approved feature spec into an implementation plan for work with multiple meaningful steps. Skip a separate plan for small understood edits.
---
# Plan a project change

Read [principles](../../agent-harness/instructions/principles.md), the spec and relevant
source. Verify that the user approved the current spec before drafting a plan,
including for a plan-only request. If spec approval is pending, use project-design
and wait for the user. Existing requirements, authorization, and project
conventions remain binding.

Map affected components, callers, tests, and configuration using
[semantic navigation](../../agent-harness/references/code-navigation.md) when needed. Create
tasks that each deliver a meaningful, verifiable result. Name real file paths,
dependencies, intended behavior, checks, and expected results. Use the
[feature execution](../../agent-harness/references/feature-execution.md) rules to assign each
implementation task an execution mode and identify which tasks become ready
after a prerequisite. Fold setup into the task that needs it when it has no
separate outcome.

For Kratos domain or layer changes, apply [the DDD guide](../../agent-harness/references/kratos-ddd.md).
Map each changed rule to its `biz` owner and name the ports, adapter mappings,
and wiring it affects. Give each implementer the relevant boundary and an
acceptance case for the rule. Include repository checks and regeneration when
the change reaches those boundaries.

Include regression/test-first steps for meaningful logic and failures, using
[testing guidance](../../agent-harness/references/testing.md). Choose review and final
verification proportionate to risk. Include environment requirements and explicitly
unrun live checks. Do not imply model evals or external services are offline tests.

For a multi-step feature, link the written spec and save an ordered checkbox
plan before product edits.
Give each task ordered implementation steps, a verification command or concrete
check with its expected outcome, and a commit boundary. Use an adequate existing
plan and fill in missing task details before execution. Report the path in the
user's language.

The plan is ready for review when another engineer could execute each task and
judge its outcome. Present it and wait for user approval before handing off
to project-change. Stop at the plan for plan-only requests. Approval authorizes
the full plan in scope. Start execution in the approval turn and continue
through the task checkpoints to project-verify.
