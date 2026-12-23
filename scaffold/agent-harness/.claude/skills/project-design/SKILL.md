---
name: project-design
description: Brainstorm and resolve material design choices and record a spec for a multi-step feature. Reuse a sufficient written spec and keep small understood edits lightweight.
---
# Design a project change

Read [principles](../../agent-harness/instructions/principles.md) and the project's instructions.
Inspect relevant code before asking questions the repository already answers.
If evaluating approaches requires understanding code across multiple Go packages,
automatically start a bounded project-explorer task and wait for its final report
before proposing approaches. Reuse a current report that covers the same scope.
Follow the [workflow](../../agent-harness/instructions/workflow.md) for the handoff and fallback.
Use [semantic navigation](../../agent-harness/references/code-navigation.md) for local lookups.

Identify the user's outcome, acceptance criteria, compatibility constraints, and
what is outside scope. Compare the few approaches that materially affect those
criteria, starting with existing code and standard-library capabilities. Explain
the recommendation and tradeoff in the user's language.

For Kratos domain or layer changes, apply [the DDD guide](../../agent-harness/references/kratos-ddd.md).
Capture the domain vocabulary, applicable invariants and state transitions,
their owner, and any atomic write or event requirement in the spec.

Ask about unresolved decisions that materially affect the result. Draft the
spec for a multi-step feature using the path in
[feature execution](../../agent-harness/references/feature-execution.md). Record behavior,
touched boundaries, error paths, acceptance criteria and how to verify them.
Mark any open decisions, present the written spec, and ask the user to approve
the current version. End the turn while spec approval is pending. Reuse a
sufficient written spec the user has already approved. Small agreed changes can
stay in chat.

Use project-plan only after the user approves the spec and planning is in scope.
Honor design-only requests.
