# Kế hoạch triển khai: làm lại Agent Harness Kit cho Claude Code

> **Cho agent thực thi:** dùng superpowers:executing-plans (hoặc superpowers:subagent-driven-development nếu người dùng chọn) để làm từng task. Đánh dấu `- [x]` khi xong.

**Trạng thái:** người dùng đã duyệt ngày 23/12/2026.

**Mục tiêu:** Kit tự nạp trong Claude Code, dẫn người dùng qua brainstorm → spec → plan → implement và bám cấu trúc project; không còn Codex.

**Kiến trúc:** Nguồn kit ở `scaffold/agent-harness/` có đường dẫn giống hệt trong project. CLI chép file, gộp hook vào `.claude/settings.json` và giữ `CLAUDE.md` có sẵn. Quy trình nằm ở bốn skill; `project.md` là tài liệu cấu trúc luôn được nạp; hook SessionStart chỉ bổ sung phần thay đổi theo từng project.

**Công nghệ:** Go (CLI và test), Bash + jq (hook, gate), Python 3 chuẩn (evals), Claude Code.

**Spec:** [2026-12-23-agent-harness-claude-workflow-design.md](../specs/2026-12-23-agent-harness-claude-workflow-design.md)

## Ràng buộc chung

- Làm trên nhánh `feat/agent-harness-claude-workflow`, mỗi task một commit theo Conventional Commits. Không push. Duyệt plan là đồng ý cho các commit này.
- Commit đầu tiên gồm cả spec và plan này.
- Mỗi commit phải qua `go vet ./...` và `go test ./...` ở gốc repo.
- File kit viết bằng tiếng Anh. `scaffold/base` và nội dung kit ngoài `references/` không nhắc miền Order.
- Không sửa tay file generated. Không sửa spec và plan cũ trong `docs/superpowers/`.
- Không chép câu chữ của superpowers.
- Script chạy được với Bash 3.2 (macOS) và không cần công cụ nào ngoài git, jq, awk.

## Cần chú ý khi review

Mỗi dòng có test ở task ghi trong ngoặc.

1. Project cũ có `agent-harness-codex` trong `.boilerplate.json`: mọi lệnh CLI vẫn chạy, file Codex còn nguyên. (Task 1)
2. `.claude/settings.json` có sẵn `permissions` và hook riêng: giữ hết; cài lại không nhân đôi hook. (Task 2)
3. Project nằm ở đường dẫn có dấu cách, hoặc phiên chuyển sang thư mục con sau khi mở ở gốc: hook vẫn chạy. Khi mở Claude ngay từ thư mục con, Claude Code không nạp `settings.json` của gốc nên hook không chạy; `CLAUDE.md` và thông báo của commit gate hướng dẫn mở lại từ gốc. (Task 2)
4. Reviewer thứ hai báo lỗi sau khi reviewer đầu cho đạt: gate phải chặn. (Task 3)
5. Project đã có `CLAUDE.md`: không bị ghi đè, người dùng thấy cách nạp `project.md`. (Task 4)

---

### Task 1: Gỡ Codex

**File**
- Xóa: `scaffold/agent-harness/.agents/`, `scaffold/agent-harness/.codex/`, `internal/project/source_mcp_test.go`
- Sửa: `internal/project/scaffold.go`, `commands.go`, `project.go`; `internal/cli/cli.go:31-32`; `scripts/harness_examples.go:35-39`; `commit-gate.sh` (bỏ nhánh `.codex/go-harness`)
- Test: `internal/project/{project,compose,skeleton,skeleton_docs}_test.go`, `scripts/harness_examples_test.go`

**Interface tạo ra**
- `const retiredCodexComponent = "agent-harness-codex"`; bỏ `codexHarnessComponent`, `codexCommitGate`.
- `const harnessReferenceDir` thay `harnessReferenceDirs`.

**Các bước**
- [x] Tạo nhánh.
- [x] Viết test `TestRetiredCodexComponent`: manifest `["rest","agent-harness-codex"]`, `["rest","agent-harness"]` và `["rest","agent-harness-claude-code","agent-harness-codex"]` đều đọc được, lần lượt ra `[rest]`, `[rest, agent-harness-claude-code]`, `[rest, agent-harness-claude-code]`. Manifest trùng tên hoặc có tên lạ vẫn báo `invalid components`.
- [x] Viết test `TestAddRetiredCodexComponent`: `Add(..., ["agent-harness-codex"])` trả lỗi `component "agent-harness-codex" is no longer supported; use "agent-harness-claude-code"`. Sau khi `add` component khác, file `.codex/config.toml` có sẵn không đổi và `.boilerplate.json` không còn mục Codex.
- [x] Chạy hai test, xác nhận trượt.
- [x] Sửa `readManifest`: lọc `retiredCodexComponent` trước khi gọi `ParseNames`; bỏ `want++`. Sửa `ParseNames`: alias chỉ chọn Claude, tên Codex trả lỗi trên. Xóa mục catalog và đoạn chép gate trong `render`.
- [x] Gộp `TestAddAgentHarness` và `TestAddAgentHarnessSeparately` thành một test cho Claude: xung đột file, danh sách file, manifest, `add` lặp lại.
- [x] Đổi các test và `harness_examples` còn dùng hai thư mục sang một.
- [x] `go vet ./... && go test ./... && go run ./scripts harness_examples --check`: đạt.
- [x] Commit `feat!: remove the Codex agent harness`.

### Task 2: Bố cục tự nạp

**File**
- Chuyển trong `scaffold/agent-harness/.claude/`: `agent-harness/skills/*` → `skills/*`; `agent-harness/agents/*` → `agents/*`
- Tạo: `scaffold/agent-harness/.claude/settings.json`, `internal/project/harness.go`, `internal/project/harness_test.go`
- Xóa: `.claude/agent-harness/.claude-plugin/`, `.claude/agent-harness/hooks/hooks.json`
- Sửa: `hooks/session-context.sh`, `hooks/review-complete.sh`, liên kết trong skill và agent, `scaffold.go` (catalog), `project.go` (`addComponents`), `references/claude-capabilities.md`

**Interface tạo ra**
- `func mergeHarnessSettings(existing, kit []byte) ([]byte, error)`: thêm vào `hooks.<event>` những nhóm hook chưa có lệnh trùng `command`; giữ mọi khóa khác. Kết quả giống hệt `existing` khi không có gì để thêm.
- `func installHarness(root *os.Root, files map[string][]byte) ([]rewrite, error)`: nếu project đã có `.claude/settings.json` thì chuyển file này từ `files` sang `rewrite`. `addComponents` gọi hàm này khi thêm `claudeHarnessComponent`.
- Catalog của Claude trỏ tới `agentHarnessSource + "/.claude"`.

**Nội dung `settings.json`:** chỉ có khóa `hooks`. Lệnh có dạng `bash "$CLAUDE_PROJECT_DIR/.claude/agent-harness/hooks/<tên>.sh"`. Matcher của SubagentStop là `^project-reviewer$`.

**Các bước**
- [x] Viết test `TestMergeHarnessSettings` theo bảng: `{}`; có `permissions`; có hook riêng cùng event; đã có hook của kit (kết quả giống từng byte); chuỗi có `&&` và `<` không bị đổi thành mã `\u`; JSON hỏng, `hooks` sai kiểu thì báo lỗi có tên `.claude/settings.json`.
- [x] Viết test `TestAddHarnessMergesSettings`: `add` giữ khóa cũ; JSON hỏng thì `add` lỗi và cây thư mục không đổi; trùng `.claude/skills/project-debug/SKILL.md` thì báo `already exists`.
- [x] Viết test `TestHarnessHooksRun`: tạo project trong thư mục có dấu cách, lấy từng lệnh từ `settings.json`, chạy từ thư mục con với `CLAUDE_PROJECT_DIR` và payload mẫu. Lệnh thoát 0, stdout là JSON; `format-go.sh` định dạng được file Go.
- [x] Viết test `TestHarnessLinks`: mọi liên kết tương đối trong Markdown của kit tồn tại; mọi `SKILL.md` và agent có `name` khớp tên thư mục hoặc file và có `description`; không còn chuỗi `CLAUDE_PLUGIN_ROOT`, `agent-harness:` hoặc `codex` (không phân biệt hoa thường).
- [x] Chạy test, xác nhận trượt; chuyển file và viết mã cho tới khi đạt.
- [x] Chạy `claude -p --model haiku` trong project tạm, hỏi danh sách skill và agent: thấy đủ skill của kit mà không có `--plugin-dir`.
- [x] `go vet ./... && go test ./...`: đạt.
- [x] Commit `feat: load the agent harness without a plugin flag`.

### Task 3: Sửa commit gate

**File**
- Sửa: `scaffold/agent-harness/.claude/agent-harness/scripts/commit-gate.sh`, `hooks/review-complete.sh`
- Test: tạo `internal/project/harness_gate_test.go`

**Hành vi cần có**
- `record-review` với kết luận khác PASS xóa `reviewer` và `checked` của cùng snapshot, in lý do ra stderr.
- Dòng cuối được bỏ khoảng trắng, backtick và `*` ở hai đầu rồi mới so khớp chính xác.
- `review-complete.sh` trả `{"systemMessage": "..."}` khi duyệt không được ghi hoặc thiếu `jq`; vẫn thoát 0.
- `install` thay hook cũ nếu hook là file thường có dòng `# Agent Harness Kit pre-commit hook and staged-review workflow.`; hook khác và symlink giữ nguyên, thoát 1.
- `go_paths` đổi tên thành `gated_paths`, thêm `':(glob)**/*.proto'`.
- `check` mặc định: sau `go test` và `go vet` của từng module, chạy `make lint-arch` nếu `Makefile` của module có target này. Trượt thì in `agent-harness: make lint-arch failed in <module>; the first run downloads the tool and needs network access.` Lệnh khai báo sau `prepare --` vẫn thay toàn bộ bộ mặc định.

**Các bước**
- [x] Viết test trong repo Git tạm với module Go nhỏ: `TestGateApprovalFlow` (guard chặn trước review, chặn trước check, cho qua sau check, chặn khi index đổi), `TestGateRevokesApproval`, `TestGateAcceptsWrappedPass` (`` `...` ``, `**...**`, dấu cách cuối; `PASS` kèm chữ khác vẫn bị từ chối), `TestGateInstallUpgrades`, `TestGateCoversProto`, `TestGateRunsArchLint` (Makefile giả có `lint-arch` thành công, thất bại, không có target), `TestReviewHookReportsMissingJQ`.
- [x] Chạy test, xác nhận các hành vi mới trượt; sửa script tới khi đạt.
- [x] Chạy `bash -n` cho mọi script của kit bằng `/bin/bash`.
- [x] `go vet ./... && go test ./...`: đạt.
- [x] Commit `fix: make the harness commit gate revoke, report and upgrade`.

### Task 4: `CLAUDE.md`, `project.md` và ngữ cảnh đầu phiên

**File**
- Tạo: `scaffold/agent-harness/CLAUDE.md`, `.claude/agent-harness/instructions/project.md`
- Sửa: `instructions/principles.md`, `hooks/session-context.sh`, `scaffold.go` (catalog thêm `agentHarnessSource + "/CLAUDE.md"`), `harness.go`, `commands.go` (`Add`)

**Interface tạo ra**
- `installHarness` bỏ `CLAUDE.md` khỏi `files` nếu project đã có.
- `const harnessImport = "@.claude/agent-harness/instructions/project.md"`. Sau khi thêm kit, `Add` in `CLAUDE.md was kept. Add this line to it: @.claude/agent-harness/instructions/project.md` nếu file có sẵn chưa chứa dòng này.

**Nội dung**
- `CLAUDE.md`: tên file là tiêu đề, dòng nạp `project.md`, và một mục trống để người dùng ghi quy tắc riêng.
- `project.md` (tối đa 700 từ): bản đồ thư mục; bảng lớp DTO/DO/PO và quy tắc import; lệnh `make`; file generated không sửa tay; bảng chọn quy trình; quy tắc duyệt; ưu tiên quy trình này và `docs/specs`, `docs/plans` khi có plugin quy trình khác; liên kết tới ba tài liệu cấu trúc.
- `session-context.sh` (tối đa 150 từ): component đã cài từ `.boilerplate.json`; plan còn ô `- [x]` cùng `Status`; nhắc cài commit gate khi repo chưa có hook; báo thiếu Git hoặc `gopls`. Không lặp nội dung `project.md`.

**Các bước**
- [x] Viết test `TestHarnessClaudeMD`: `new` tạo `CLAUDE.md` có `harnessImport`; `add` giữ nguyên file cũ và in hướng dẫn; file cũ đã có dòng nạp thì không in.
- [x] Viết test `TestSessionContext`: đủ component; nêu plan dở dang; không nêu plan đã xong; có và không có gate; ngoài Git; thiếu `.boilerplate.json` vẫn trả JSON hợp lệ.
- [x] Viết test giới hạn số từ và mở rộng `skeletonGuides` để kiểm tra mọi đường dẫn trong `project.md` tồn tại ở project `none`.
- [x] Chạy test, xác nhận trượt; viết nội dung và mã tới khi đạt.
- [x] `go vet ./... && go test ./...`: đạt.
- [x] Commit `feat: give generated projects a CLAUDE.md with the layering contract`.

### Task 5: Bốn skill của quy trình

**File**
- Tạo: `.claude/skills/brainstorm/SKILL.md`, `write-spec/{SKILL.md,spec-template.md}`, `write-plan/{SKILL.md,plan-template.md}`, `implement-plan/SKILL.md`
- Xóa: `.claude/skills/project-design/`, `.claude/skills/project-plan/`, `references/feature-execution.md`, `instructions/workflow.md` (giữ tới task này vì skill cũ còn dẫn tới)
- Sửa: `project-change`, `project-debug`, `project-review`, `project-verify`, `frontend-change`, ba agent, `add-a-resource.md`

**Yêu cầu nội dung**
- Mỗi skill quy trình có: khi nào dùng, điều kiện vào, các bước, điểm dừng, bước kế tiếp. Tối đa 600 từ mỗi file, không kể mẫu.
- `brainstorm`, `write-spec`, `write-plan` kết thúc lượt bằng một câu hỏi duyệt. Mỗi skill nêu rõ điều gì không phải là duyệt và cách xử lý "làm luôn".
- Câu hỏi duyệt kèm đường dẫn file. "Làm luôn" cần nhiều task thì ghi plan với `Status: Not reviewed`.
- Việc nhỏ và "làm luôn" không tự commit. Project chưa có Git thì không commit, chỉ gợi ý khởi tạo.
- Agent trả lời và viết spec, plan theo ngôn ngữ của người dùng.
- `spec-template.md`: `Status`, mục đích, phạm vi, hướng đã chọn, bảng lớp như trong thiết kế, component cần có, tiêu chí chấp nhận.
- `plan-template.md`: `Status`, liên kết spec, nhánh, và task có lớp, file, interface, file mẫu hoặc `none` kèm tài liệu, test, lệnh kiểm tra, commit.
- `implement-plan`: kiểm tra `Status`; tạo nhánh khi ở `main` hoặc `master`; test trước; chạy `go test ./...`, `go vet ./...`, `make lint-arch`; review từng task bằng `project-reviewer`; gate khi đã cài; không hỏi giữa các task; bốn lý do được dừng; tiếp tục sau khi mất ngữ cảnh.
- `project-implementer` thêm công cụ `Bash`, chỉ chạy test và lệnh sinh mã; không commit.

**Các bước**
- [x] Viết test `TestHarnessWorkflowSkills`: đúng chín skill; skill cũ không còn; bốn skill quy trình dẫn tới skill kế tiếp; `write-spec`, `write-plan`, `implement-plan` và ba agent dẫn tới `kratos-ddd.md`, `pattern-map.md`, `add-a-resource.md`; mẫu spec có đủ sáu dòng lớp; giới hạn số từ.
- [x] Chạy test, xác nhận trượt; viết nội dung tới khi đạt.
- [x] `go vet ./... && go test ./...`: đạt.
- [x] Commit `feat: guide features through brainstorm, spec, plan and implementation`.

### Task 6: Evals và CI

**File**
- Sửa: `evals/workspace.py` (bỏ chép `AGENTS.md`), `evals/project-*/{eval.py,README.md}` (`AGENTS.md` → `CLAUDE.md`, bỏ Codex và `--plugin-dir`), `.github/workflows/go.yml`
- Tạo: `evals/workflow/{eval.py,test_eval.py,README.md}`

**Interface tạo ra**
- `python3 evals/workflow/eval.py run <thư-mục-mới> [--case feature|small|just-do-it] [--model M]`: tạo project `--example none` với `rest` và kit, chạy `claude -p --output-format json`, tiếp các lượt bằng `--resume`, lưu nhật ký và diff từng lượt.
- `def grade_turn(stage, changed, files) -> list[str]`: trả danh sách vi phạm; hàm thuần để test không cần model. `stage` là một trong `brainstorm`, `spec`, `plan`, `implement`, `small`, `just-do-it`.
- Quyền công cụ được cấp giới hạn trong thư mục tạm; không dùng cờ bỏ qua mọi quyền.

**Các bước**
- [x] Viết test cho `grade_turn`: mỗi stage một trường hợp đạt và một trường hợp vi phạm (sửa mã khi chưa duyệt; plan có trước khi duyệt spec; mã sai lớp; việc nhỏ tạo spec).
- [x] Chạy test, xác nhận trượt; viết `eval.py` tới khi đạt.
- [x] Thêm bước CI `python3 -m unittest discover -s evals/<tên> -p 'test_*.py'` cho explorer, reviewer và workflow.
- [x] Chạy cả ba bộ unit test và `go test ./...`: đạt.
- [x] Commit `test(evals): cover the approval workflow in generated projects`.

### Task 7: Tài liệu

**File:** `README.md`, `docs/cli.md`, `AGENTS.md`, `scaffold/base/README.md`, `scaffold/examples/order/README.md.tmpl`, `scaffold/base/.dockerignore`

**Các bước**
- [x] Bỏ Codex và `--plugin-dir`. Mô tả bốn bước, lối tắt, cài commit gate và `CLAUDE.md`.
- [x] Thêm mục cập nhật project cũ bằng tay: commit trước, gỡ `.claude/agent-harness`, bỏ hai mục harness khỏi `.boilerplate.json`, chạy `go-fullstack add agent-harness`, chạy lại `install`. Chạy thử đúng các bước này trên một project sinh bằng CLI ở commit `b6943c9`.
- [x] `grep -rni codex` ngoài `docs/superpowers/` chỉ còn mã xử lý component đã ngừng, test của nó và dòng cập nhật project cũ.
- [x] `go test ./...`: đạt.
- [x] Commit `docs: describe the Claude Code workflow harness`.

### Task 8: Kiểm chứng bằng Claude Code thật

**Các bước**
- [ ] Chạy `evals/workflow` với `feature`, `small`, `just-do-it` trên project mới. Mỗi lượt phải đạt điều kiện trong bảng kiểm chứng của spec.
- [x] Chạy `feature` thêm một lần khi plugin superpowers đang bật: vẫn dùng `docs/specs`, `docs/plans`.
- [x] Trong project của ca `feature`, cài gate và hoàn tất một commit qua review thật để xác nhận hook SubagentStop ghi được duyệt.
- [x] Trượt thì sửa skill và chạy lại ca đó. Ghi mọi lần chạy, kể cả lần trượt, vào phần kết quả bên dưới.
- [x] Chạy `go vet ./...`, `go test ./...`, `make test-skeleton`, `go run ./scripts harness_examples --check` lần cuối.
- [x] Một reviewer mới đọc toàn bộ diff của nhánh so với `main`; sửa các lỗi được xác nhận.
- [x] Commit `test: record the harness workflow results`.

## Kết quả kiểm chứng

Ngày 24/12/2026, Claude Code 2.1.332, model chính `claude-opus-5-5`, subagent
`claude-sonnet-5-5`. Chi phí là số Claude Code báo ở lượt
cuối; con số này cộng dồn theo phiên, không phải của riêng một lượt.

| Lần chạy | Kết quả | Chi phí (USD) | Ghi chú |
|---|---|---|---|
| `small` | PASS | 0,27 | Một lượt, không tạo spec hay plan. |
| `just-do-it` | PASS | 1,37 | Một lượt, có reviewer độc lập, không commit. |
| `feature`, commit gate, lần 1 | FAIL ở lượt 6 | 1,32 | Lượt 1–5 đạt. Allowlist của eval thiếu `go-fullstack add`; đã sửa eval. |
| `feature`, kèm superpowers 7.0.2, lần 1 | FAIL ở lượt 5 | 4,52 | Lượt 1–4 đạt, cùng lỗi allowlist. Vẫn dùng `docs/specs` và `docs/plans`. |
| `feature`, commit gate, lần 2 | FAIL ở lượt 5 | 10,19 | Xong cả bốn task, năm commit qua gate, mỗi task có một reviewer; `go test`, `go vet`, `make lint-arch` đạt. Ô duy nhất còn mở là migration Atlas đầu tiên: máy chạy không có `atlas`. Claude báo bước này chưa làm và không tick. |
| `feature`, kèm superpowers 7.0.2, lần 2 | FAIL ở lượt 6 | 8,94 | Lượt 5 xong ba task, đưa spec về `Draft` vì `oauth2` cần scope rồi xin duyệt lại, đúng quy tắc; runner khi đó chưa hỗ trợ nên đã sửa và cho phiên chạy tiếp. Lượt 6 xong task cuối; test, vet và lint đạt. Ô duy nhất còn mở là chạy thử server, vì phiên eval không được cấp quyền. |

Chưa có lần chạy `feature` nào đạt PASS trọn vẹn. Muốn có, cần chạy lại trên máy
có `atlas` và Docker, với quyền chạy thử server.

Các lần chạy trước đó đặt project trong thư mục scratchpad của phiên Claude
Code, nơi `CLAUDE.md` không được nạp, nên không hợp lệ: `small` PASS (0,44 USD),
`just-do-it` PASS (1,09 USD), `feature` FAIL ở lượt 5, hai lần `feature` khác bị
dừng giữa chừng. Runner nay hỏi thử trước mỗi lần chạy để phát hiện lỗi này.

Thử riêng khi mở Claude Code từ thư mục con (Sonnet, 0,28 USD): vẫn vào
brainstorm và không sửa gì, nhưng không nhắc mở lại từ thư mục gốc.

Kiểm tra cuối trên repo: `go vet ./...`, toàn bộ test Go (`internal/project`
81/81), `make test-skeleton`, `harness_examples --check` và 15 unit test của
eval đều đạt. Chưa kiểm chứng: migration Atlas, MySQL thật và IdP thật trong
project mà eval tạo ra.
