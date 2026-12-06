---
name: go-design
description: Resolve material design choices and record a spec for a multi-step Go feature. Reuse a sufficient written spec and keep small understood edits lightweight.
---
# Design a Go change

Read [principles](../../instructions/principles.md) and the project's instructions.
Inspect relevant code before asking questions the repository already answers.
Use [semantic navigation](../../references/code-navigation.md) or a bounded
go-explorer task for unfamiliar cross-package behavior.

Identify the user's outcome, acceptance criteria, compatibility constraints, and
what is outside scope. Compare the few approaches that materially affect those
criteria, starting with existing code and standard-library capabilities. Explain
the recommendation and tradeoff in the user's language.

Resolve missing decisions that affect the result; otherwise use judgment within
the authorized scope. Once the design is actionable, write a spec file for a
multi-step feature using the path
in [feature execution](../../references/feature-execution.md). Record behavior,
touched boundaries, error paths, acceptance criteria and how to verify them.
Reuse a sufficient written spec. Small agreed changes can stay in chat.

Done when the design is actionable and important decisions are resolved. Use
go-plan for multi-step implementation when planning is in scope. Resolve material
decisions before implementation and honor design-only requests.
