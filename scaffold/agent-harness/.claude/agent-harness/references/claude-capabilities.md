# Claude Code capability mapping

| Core capability | Claude Code access |
| --- | --- |
| Source/instructions | Read, Glob, Grep |
| Semantic Go queries | LSP with the official gopls-lsp plugin and gopls on PATH |
| Sub-agent invocation | Agent in clients exposing it; older clients may name it Task |
| Edits and check commands | Main agent's authorized tools; project-implementer can Edit/Write its assigned task in sub-agent mode |
| Skill invocation | Skill or `/agent-harness:project-design` and the other packaged skill names |

Query actual tools before claiming a capability. LSP operation names typically
include goToDefinition, findReferences, goToImplementation, documentSymbol,
workspaceSymbol, prepareCallHierarchy, incomingCalls, and outgoingCalls, but only
use operations exposed by this session. Workers need LSP in their actual
tool pool; test foreground/background separately on supported Claude versions.
Invoke each role with its plugin-qualified Agent type
(`agent-harness:project-explorer`, `agent-harness:project-implementer`, or
`agent-harness:project-reviewer`). Request foreground execution when the tool supports
it. If it returns a background launch, resume the approved plan when its
final report is delivered. A launch acknowledgment is not completion.
Main inspects the diff, runs checks and makes the task commit after required
review, then starts the next ready task without a new user prompt.

Instructions and references inside the plugin are reachable through
`${CLAUDE_PLUGIN_ROOT}` in generated agent context and hook commands. Source core
links use a layout also preserved in the artifact. No MCP server or extra Go LSP
registration is bundled. Report unsupported operations and bounded fallback.
