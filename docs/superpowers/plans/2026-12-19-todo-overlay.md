# Todo thành overlay trong scaffold/examples/todo — Kế hoạch

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development.

**Goal:** Cây gốc repo là khung không có Todo (buildable, testable). Todo là overlay trong `scaffold/examples/todo/`, CLI áp lên khi `--example todo`.

**Spec:** `docs/superpowers/specs/2026-12-19-skeleton-without-todo-design.md` (nền) và chỉ dẫn của người dùng ngày 19/12/2026: "không cần quan tâm các dự án đang chạy, cứ sửa thẳng; mất test thì viết lại".

## Global Constraints

- Không cần giữ output Todo giống từng byte và không cần tương thích dự án đã sinh trước đó. `TestSourcePathsTodoMatchesLegacy` và manifest legacy (không có `example` = todo) có thể sửa hoặc bỏ nếu cản trở; ghi lý do vào báo cáo. Giữ manifest `version: 2` cho none; todo có thể ghi `example: todo` rõ ràng.
- Dự án sinh ra (`none` và `--example todo`) phải build, pass `go vet`, `go test ./...`, `archtest`, `go-arch-lint` v1.19.3 check. Đây là tiêu chí chấp nhận chính, thay cho golden byte.
- Layering contract trong CLAUDE.md. Không secret. Không push.
- Code Todo trong overlay mang đuôi `.go.tmpl` (vì import `internal/data/ent`, `api/todo/v1` không còn ở gốc). Không đặt `go.mod` lồng trong overlay.
- Sau mỗi task `go vet ./...` và `go test -short ./...` xanh; `template.go` (go:embed) sửa trong cùng commit với việc chuyển file.
- Demo vận hành (`deploy/kubernetes`, `deploy/observability`, `examples/keycloak`, stack `compose.yaml` chạy trên cây gốc Todo, Dockerfile gốc, evals/workspace.py): ngoài phạm vi; để nguyên, nếu hỏng do việc chuyển thì ghi vào báo cáo kèm danh sách, không sửa. Không viết lệnh `absorb`. Job CI `example-todo` chạy trên mọi PR.

## Thiết kế (tóm tắt)

- `sourcePaths` vẫn trả đường dẫn logic; `render` đọc file từ cây gốc, và nếu example là `todo` thì hợp thêm file từ `scaffold/examples/todo/<target>` (overlay thắng; `.go.tmpl` bỏ `.tmpl`). Overlay chỉ áp cho path mà `sourcePaths(names,"todo")` chọn, nên vẫn tách theo component.
- Cây gốc sau cùng = nội dung `scaffold/skeleton/**` hiện tại (dạng none), `scaffold/skeleton/` và `skeletonVariants` bị xóa. Token `{{SERVICE_NAME}}`, `{{ENV_PREFIX}}`, `{{MODULE}}` vẫn thay cho mọi file. File Go ở gốc có token vẫn phải biên dịch được (nằm trong chuỗi).
- Bản Todo của các file có hai dạng (cmd/server/components/*, internal/server/*, internal/data/data.go, internal/conf/conf.proto, internal/observability/operation.go, internal/transport/kafka/metrics.go, internal/openapi/openapi.go, openapi-ts.config.mjs, README.md, Makefile, Dockerfile, .gitlab-ci.yml, configs/*, web/*) chuyển vào overlay làm bản thay thế; bản none thành file thật ở gốc.
- Chỉ Todo: `api/todo/v1`, `internal/biz/todo*`, `internal/data/{todo*,outbox_metrics}`, `internal/data/ent`, `internal/service/todo*`, `atlas.hcl`, `deploy/migrations`, `configs/todo.yaml`, `web/{todo.css,todos.ts,list-page.ts}`, `clients/typescript/generated`, `web/.lint/pagination.test.mjs`, `.github/workflows/frontend-contract.yml`, `compose.yaml` nguồn (nếu `renderComposeFor` đọc nó) đi vào overlay.
- `go.mod/go.sum` gốc là nguồn pin cho dự án sinh ra: `go mod tidy` ở gốc có thể bỏ module chỉ Todo dùng; thêm file `//go:build tools` blank-import hoặc cơ chế tương đương để pin còn nguyên.
- `scripts/harness_examples.go` đọc nguồn từ `scaffold/examples/todo/`. `skeleton_drift_test.go` đổi nguồn: "real" = overlay, "skeleton" = file gốc; vẫn bắt lệch.
- Test Todo không còn chạy trên cây gốc: viết lại hoặc chuyển sang job CI `example-todo` sinh dự án `--example todo` (components rest,grpc,consumer,worker,oauth2,cronjob,frontend-react, module `github.com/viktorngo/go-fullstack` để phép thay module là đồng nhất) rồi chạy `go vet`, `go test ./...` (MySQL cho outbox test), `go generate ./internal/data/ent` so diff. Thêm `TestRootTreeHasNoTodo` quét cây gốc theo `git ls-files` (loại `scaffold/examples/`, harness examples, docs, evals, `examples/`, `deploy/` demo).

## Tasks

### Task 1: Cơ chế overlay và materialize
Thêm resolver overlay vào `render`, `scaffold/examples/todo/` (rỗng, có README mô tả quy ước), dòng embed, `scripts/example_todo` (materialize dự án Todo vào thư mục cho trước, dùng `newProject`), job CI `example-todo`. Test: overlay file thắng file gốc cho example todo và bị bỏ qua cho none; `.go.tmpl` bỏ đuôi; overlay chỉ áp cho path được chọn. Kiểm: toàn bộ test hiện có vẫn xanh.

### Task 2: Chuyển text, cấu hình và web sang overlay
Chuyển các file không phải Go (README, Makefile, Dockerfile, .gitlab-ci.yml, configs, web, .lint, client TS generated, frontend-contract.yml, openapi-ts.config.mjs) theo thiết kế: bản Todo vào overlay, bản none (từ `scaffold/skeleton`) thành file thật. Cập nhật `template.go`, test, `renderComposeFor`. Kiểm: dự án none và todo sinh ra pass tiêu chí chấp nhận (build, test, archtest, arch-lint, frontend lint nếu có).

### Task 3: Chuyển Go, ent, api, migrations; xóa skeleton
Root `cmd/server`, `internal/server`, `internal/data/data.go`, `conf.proto` (sinh lại `conf.pb.go`), `internal/observability`, `internal/transport/kafka/metrics.go`, `internal/openapi` thành dạng none; code Todo vào overlay (`.go.tmpl`); xóa `scaffold/skeleton/` và `skeletonVariants`/`skeletonFiles` cũ nếu thừa; viết lại hoặc chuyển các test chỉ-gốc dùng Todo (oauth2_grpc/http test, grpc_trace_test, ...) bằng service giả; pin go.mod. Kiểm như Task 2 cộng `go build ./...` ở gốc, `grep -ri todo` gốc.

### Task 4: Harness, dọn dẹp, tài liệu
`harness_examples` đọc từ overlay (bỏ bước CI so sánh thừa), `skeleton_drift_test` đổi nguồn, `TestRootTreeHasNoTodo`, cập nhật README/AGENTS.md/CLAUDE.md/Makefile/go.yml/docs cho cấu trúc mới, nêu rõ danh sách demo vận hành bị ảnh hưởng.
