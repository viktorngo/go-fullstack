# Semantic navigation

Start from the question, not an exhaustive repository scan. Read project instructions
and identify the module root, build constraints, entry point, and relevant symbols.

| Question | Preferred evidence |
| --- | --- |
| Where is this symbol/type defined? | Definition/type definition, then read the declaration |
| Which code references this exact symbol? | References, then inspect relevant callers |
| Which types implement this interface? | Implementation query when exposed by the client |
| Which functions call this function? | Incoming/outgoing call hierarchy when exposed, plus source |
| Where is a route, SQL fragment, config key, or message? | Text search and source inspection |

gopls is the preferred semantic engine for Go. Check that the host exposes the
needed operation and that the workspace loaded; a binary on PATH is insufficient.
Do not invent a tool or substitute a text match while calling it a semantic result.
An empty response from a broken workspace does not establish the absence of callers.
References only identify uses of the queried symbol; they do not establish whether
other declarations share its name. When disambiguation is requested, inspect symbol
search or declaration matches separately. Describe observed operations and failures
without inventing global protocol restrictions from a single query's result.
Answer the scoped question with verified qualified names and locations. A list of
relevant identities need not be an exhaustive catalog. Do not add repository-wide
symbol totals or uniqueness claims without a separate checked enumeration; when a
count is requested, derive it from that enumeration. Prefer locations over code
reconstruction, and quote any necessary source excerpt faithfully.

Without the LSP tool, an agent that has Bash runs the same queries with the gopls
command, from the module root:

| Query | Command |
| --- | --- |
| Find a symbol | `gopls workspace_symbol <name>` |
| Definition | `gopls definition <file.go:line:column>` |
| References | `gopls references <file.go:line:column>` |
| Implementations | `gopls implementation <file.go:line:column>` |
| Callers and callees | `gopls call_hierarchy <file.go:line:column>` |

The position is that of the symbol's name. An agent without Bash asks the main
agent for the result.

If an operation is unavailable, combine available semantic operations with reading
connected code. If the service fails, report the failure and the bounded text-search
fallback. Do not claim complete reference or implementation coverage. Include build
tags/module limits where relevant. Static relationships do not prove runtime paths.

Return the answer, source locations, semantic queries actually performed, relevant
callers/implementations/tests, and unresolved questions. Keep raw result dumps out
of the main conversation. Diagnostics help navigation but do not replace build/tests.
