# Bố cục mã CLI — Kế hoạch

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:subagent-driven-development.

**Goal:** Đưa mã CLI ra khỏi gốc repo; chỉ `main.go` ở lại gốc.

**Spec:** docs/superpowers/specs/2026-12-20-cli-layout-design.md (đã được người dùng duyệt 20/12/2026).

## Global Constraints
- Bố cục đích: `main.go` (gọi `cli.Run`, nhúng `go.mod`/`go.sum` rồi truyền xuống); `internal/cli` (usage, run, prompt, flag từ main.go); `internal/project` (scaffold.go, project*.go, compose.go, update_swagger_config.go, template phần nhúng go.mod chuyển thành tham số); `scaffold/embed.go` (package scaffold, nhúng base/examples/agent-harness); `internal/tools/tools.go` (build tag tools).
- Test đi theo mã của nó; test cần gốc repo tìm lên đến `go.mod`.
- `go install github.com/viktorngo/go-fullstack@latest`, `go run .`, `go build .` không đổi.
- Dự án sinh ra giống TỪNG BYTE CLI ở commit a05f8cd: none (9 component), todo (9 component), rest-only, module `github.com/viktorngo/go-fullstack`, harness.
- Gốc: `go build ./... && go vet ./... && go test ./...` xanh; `go mod tidy` ổn định; `make test-skeleton`, `make example-todo` (vet+test trong dự án), `harness_examples --check` xanh; CI YAML hợp lệ.
- Cập nhật mọi tham chiếu tới file đã chuyển (Makefile, CI, scripts, AGENTS.md/CLAUDE.md, README, docs/cli.md, scaffold README); không sửa spec/plan lịch sử.
- Không push. Mỗi commit giữ build/vet/test xanh.

## Tasks
### Task 1: Chuyển mã CLI vào internal/ và scaffold/embed.go
Thực hiện toàn bộ bố cục đích, sửa test, tài liệu, Makefile, CI, `.gitattributes`/`.gitignore` nếu cần, kiểm so sánh byte.
