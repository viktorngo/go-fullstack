---
name: go-design
description: Clarify unresolved behavior or design choices for a Go feature before implementation. Use an existing sufficient spec directly; do not expand small understood changes into a design exercise.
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
the authorized scope. Record a short design for a substantial change, including
behavior, touched boundaries, error paths, and verification. Small agreed changes
can stay in chat. Follow an existing requested documentation destination.

Done when the design is actionable and important decisions are resolved. Use
go-plan for multi-step implementation; do not implement speculative features while
the requested outcome is still unresolved.
