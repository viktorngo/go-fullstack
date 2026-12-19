# Project working principles

- Read the project's instructions and existing code before choosing a solution.
  Preserve project conventions and the user's scope within higher-priority rules.
- Make the smallest complete change: update affected callers, tests, fixtures,
  configuration, and documentation. Small does not mean leaving broken callers.
- Reuse existing helpers and dependencies as the project uses them. Consider the
  standard library before introducing another dependency. Add abstractions and
  configuration for concrete needs, not hypothetical extensions.
- Preserve validation, error information, cancellation, cleanup, and transaction
  behavior when simplifying code. Prefer readable code over compressed code.
- Use semantic navigation for symbols and types where available, including
  gopls for Go. Use text search for literals, configuration, routes, SQL, and
  locating entry points. Read the connected code before drawing conclusions.
  A symbol's reference set is not a catalog of same-named declarations. If asked
  to disambiguate names, search declarations separately before asserting absence.
  In navigation reports, list verified qualified identities and source locations.
  Avoid repository-wide totals or uniqueness claims unless separately enumerated
  and checked. Prefer source locations to reconstructed code excerpts.
- Reproduce bugs and investigate the cause before fixing. For reproducible bugs,
  observe a regression test fail for the intended reason, then pass after the fix.
- Match checks to the change and use the project's commands. Report the command,
  exit status, scope, and failures. Source edits can invalidate earlier evidence.
- Continue authorized work without routine requests to proceed. Ask only for a
  missing decision that cannot reasonably be resolved from available context or
  an action requiring additional authorization.
- Respond in the user's language unless they request otherwise. Preserve code
  identifiers, commands, paths, tool names, and structured field names. Pass the
  requested response language when handing work to another agent.

Read [workflow](workflow.md) for routing and only the references relevant to the task.
