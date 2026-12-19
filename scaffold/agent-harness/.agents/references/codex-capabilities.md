# Codex capability mapping

Skills are project-local `.agents/skills/project-*/SKILL.md`; invoke `$project-change` etc.
Custom agents are `project-explorer`, `project-reviewer` and `project-implementer` in
`.codex/agents/`. Pass a complete bounded handoff and wait for the report.
Use `fork_turns="none"` for the named workers. On the tested CLI, implicit
history-fork attempts failed before worker start; fresh-context retries succeeded.
Supply the complete bounded handoff so the worker does not need the parent chat.
For a Go edit across packages, ask project-explorer to use `go_symbol_references` on
the affected boundary symbol. Call the agent wait tool for the worker and wait
for its completed status and final response before editing. Confirm that the
report contains the actual gopls result and source locations.
Workers inherit the parent model and permissions. Their shell/apps/plugins are
disabled. Explorer and reviewer leave source unchanged. In sub-agent mode, use
`project-implementer` for one task, with the spec and plan paths, current base and
allowed files. The role edits via `apply_patch` within the host's permissions.
Use the agent wait tool to get the implementer's final report, inspect its
diff, then wait for the reviewer's final report. After checks and the task
commit, start the next ready task under the same plan approval. Release
completed workers when the host supports it.
Verify actual tool and source evidence for each role.

Use `gopls mcp` for semantic Go queries.

| Question | Available evidence |
| --- | --- |
| Workspace/module scope | `go_workspace` |
| Find a declaration | `go_search`, then read its actual source location |
| References to an exact symbol | `go_symbol_references` with file and qualified symbol |
| Package API / file dependencies | `go_package_api` / `go_file_context` |
| Workspace errors | `go_diagnostics` |
| Implementations / call hierarchy | Not dedicated tools in the tested gopls 0.21.1 MCP catalog; inspect APIs, references and source, and label that alternative |

For example, query references to `Lookup` using its defining file, or
`service.Lookup` using a file that imports service. Search is fuzzy: inspect the
qualified declarations before calling a result an exact match. A search/reference
result is not proof that no unrelated same-named declaration exists.
In observed gopls 0.21.1 MCP reference responses, reported line numbers were
zero-based. Cross-check the numbered source read before citing a one-based file
location; do not apply an offset blindly to other tools or versions.

Use `agent_harness_source.read_file`, `find_files` and `search_text` for bounded source
reading and literal searches. The reader works on regular files under the
project root, excludes known credential paths, and respects Git ignore rules
for untracked files in a worktree. A direct read through a symlink requires both
the link and its target to be in scope. Main can use its normal
authorized editing/check tools. The gopls allowlist excludes rename and
vulncheck; the kit does not import the optional upstream mandatory scan workflow.

SessionStart supplies shared instructions. PostToolUse formats Go paths from a
successful `apply_patch`; shell-based edits require explicit formatting checks.
SubagentStop records the named reviewer's approval of the staged patch.
The project installs its Git pre-commit gate separately from runtime hook trust.
Review/trust project hooks using `/hooks` before ordinary use. Live evals can vet
their known temporary scripts and bypass persisted hook trust for that invocation.
Never infer hook execution or semantic readiness from config or binary versions.
