# Claude Code capability mapping

| Core capability | Claude Code access |
| --- | --- |
| Source/instructions | Read, Glob, Grep |
| Semantic Go queries | LSP with the official gopls-lsp plugin and gopls on PATH; without the tool, the `gopls` command in Bash |
| Sub-agent invocation | Agent in clients exposing it; older clients may name it Task |
| Edits and check commands | Main agent's authorized tools; project-implementer can edit its assigned task and run tests and code generation |
| Skill invocation | Skill or `/project-change` and the other skill names in `.claude/skills` |

Query actual tools before claiming a capability. LSP operation names typically
include goToDefinition, findReferences, goToImplementation, documentSymbol,
workspaceSymbol, prepareCallHierarchy, incomingCalls, and outgoingCalls, but only
use operations exposed by this session. The tool can be missing although gopls is
on PATH and the plugin is installed. Then use the commands in
[semantic navigation](code-navigation.md). Workers need LSP in their actual
tool pool; test foreground/background separately on supported Claude versions.
Invoke each role by its Agent type (`project-explorer`, `project-implementer`,
or `project-reviewer`). Request foreground execution when the tool supports
it. If it returns a background launch, resume the approved plan when its
final report is delivered. A launch acknowledgment is not completion.
The main agent inspects the diff, runs the checks, and commits after review.

Claude Code loads the skills, agents, and hooks from the project's `.claude`
directory. Shared instructions and references are in `.claude/agent-harness`.
No MCP server or extra Go LSP
registration is bundled. Report unsupported operations and bounded fallback.
