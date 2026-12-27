# Working principles

- Read the project's instructions and the connected code before choosing a
  solution. Follow the conventions already in use.
- Make the smallest complete change: update affected callers, tests,
  configuration and documentation. Add abstractions, options and dependencies
  for concrete needs only.
- Keep validation, error information, cancellation, cleanup and transactions
  when simplifying code.
- Write the test first and see it fail for the intended reason. Find the cause
  of a bug before fixing it.
- For callers, implementations and definitions of a Go symbol, use the LSP tool,
  or `gopls` in Bash when the session has no LSP tool. Use text search for
  literals, routes, configuration and SQL. Name the locations you verified. Do
  not claim a symbol is absent or unique without searching for it.
- Report each check's command, result and scope. An edit after a check makes
  its result stale. Say what you did not run.
- Ask only for a decision that the request, the code and these documents do not
  answer.
- Reply and write specs and plans in the user's language. Keep code, commands,
  paths and the field names of the templates unchanged. Tell agents which
  language to use.
