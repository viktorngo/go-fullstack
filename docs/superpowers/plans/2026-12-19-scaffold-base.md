# Tách khung vào scaffold/base — Kế hoạch

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:subagent-driven-development.

**Goal:** Gốc repo chỉ còn mã CLI, `scaffold/`, `docs/`, `scripts/`, `evals/`, `examples/`. Toàn bộ khung dự án (không Todo) chuyển vào `scaffold/base/`; overlay Todo giữ ở `scaffold/examples/todo/`.

**Quyết định của người dùng (19/12/2026):** hướng B, "tách khung vào scaffold/base". Người dùng vẫn cho phép bỏ tương thích dự án cũ, demo vận hành và test mất thì viết lại.

## Global Constraints
- Dự án sinh ra (`none` và `--example todo`, 9 component) phải giống từng byte bản ở HEAD 861fa65 trừ thay đổi hợp lý; tiêu chí chấp nhận: build, vet, test, archtest, go-arch-lint v1.19.3, gofmt, không drift sau `make generate`.
- Code Go của khung ở `scaffold/base/**` mang đuôi `.go.tmpl` nếu không thì bị biên dịch như một phần module CLI với import sai; không đặt `go.mod` lồng (go:embed từ chối). `*_test.go` của khung cũng `.go.tmpl`.
- Test khung từng chạy tại gốc (internal/server, transport/kafka, transport/temporal, cmd/server, archtest...) nay chạy qua dự án sinh ra: thêm job CI và `make test-skeleton` (sinh `none` đủ component vào thư mục tạm rồi `go vet ./... && go test ./...`); test của CLI ở gốc giữ nguyên.
- `go.mod/go.sum/tools.go` gốc vẫn là nguồn pin cho `pinnedMod`; `tools.go` phải còn đủ blank import để `go mod tidy` ở gốc không bỏ module mà khung cần, và gốc vẫn `go build ./...`, `go vet ./...`, `go test ./...`.
- Dọn các file cùng tên: `scaffold/Makefile|Dockerfile|README.md|buf.yaml|configs|internal|oauth2-disabled.go.tmpl` thành một bộ duy nhất trong `scaffold/base/`; README của repo (gốc) chỉ nói về CLI. `agent-harness` giữ nguyên chỗ (`scaffold/agent-harness`).
- Demo (`deploy/`, `compose.yaml`, `examples/`, `evals/`) gom vào `demos/` (hoặc giữ `examples/`+`evals/`), cập nhật tham chiếu; vẫn ngưng hoạt động, ghi rõ trong README.
- Không push. Mọi commit giữ `go vet ./...` và `go test -short ./...` xanh ở gốc.

## Tasks
### Task 1: Chuyển khung vào scaffold/base
`git mv` mọi file khung (api, cmd, internal, web, configs, clients, Makefile, Dockerfile, README, buf*, openapi-ts.config.mjs, .gitlab-ci, .dockerignore... những gì `sourcePaths` render từ gốc) vào `scaffold/base/<cùng đường dẫn>`, đổi `.go` thành `.go.tmpl`; sửa `render`/`sourcePaths`/`template.go`/overlay resolver để nguồn gốc là `scaffold/base`; gộp bộ file cùng tên của `scaffold/`; sửa test, drift test, `TestRootTreeHasNoTodo` (quét `scaffold/base`), harness_examples, Makefile gốc.
### Task 2: Test khung qua dự án sinh ra + dọn demo + tài liệu
`make test-skeleton`, job CI, chuyển test khung, gom demo, cập nhật README/AGENTS.md/CLAUDE.md/docs/cli.md/overlay README theo cấu trúc mới, sửa mục "dormant demos".
