---
name: project-debug
description: Investigate a bug, crash, failing test, or unexpected behavior before proposing fixes. Use project-change directly when the cause and required change are already established.
---
# Diagnose a failure

Read [principles](../../agent-harness/instructions/principles.md), the full error, instructions,
and recent relevant changes. Record expected versus observed behavior and the
working directory, inputs, and build/environment constraints needed to reproduce.

Reproduce the symptom or collect evidence when it is intermittent. Trace the
data/error/context through connected code using
[semantic navigation](../../agent-harness/references/code-navigation.md). Ask project-explorer a
bounded question when the flow is unfamiliar. Do not log secrets to investigate.

Form a specific hypothesis and test it with the smallest informative observation
or experiment. Distinguish the cause from correlated symptoms. If the hypothesis
fails, update it from evidence; repeated failed patches call for investigation.
Read the errors, concurrency, or resource references when relevant.

Return the reproducer, evidence, root cause (or remaining uncertainty), affected
callers, and a regression case in the user's language. Hand an established fix to
[project-change](../project-change/SKILL.md), following [testing guidance](../../agent-harness/references/testing.md). If the cause
is unproven, report that clearly rather than claiming a successful repair.
