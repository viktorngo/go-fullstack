# Dự án sinh ra không có Todo mặc định: kế hoạch triển khai

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `go-fullstack new` mặc định sinh khung không có Todo nhưng có hàng rào kiến trúc bằng máy và mẫu trong harness; cờ `--example todo` sinh lại bản đầy đủ như hiện nay.

**Architecture:** Selection chuyển từ `sourcePaths(names)` sang `sourcePaths(names, example)`. Với `example == "none"`, các file Go đang chứa Todo được thay bằng biến thể trong `scaffold/skeleton/` lúc `render` (cùng cơ chế với `scaffold/oauth2-disabled.go.tmpl`). Repo template giữ nguyên Todo làm fixture và nguồn cho mẫu harness.

**Tech Stack:** Go 1.27, Kratos v3, Wire, ent, Atlas, buf, `github.com/fe3dback/go-arch-lint`, GitHub Actions (template) và GitLab CI (dự án sinh ra).

**Spec:** `docs/superpowers/specs/2026-12-19-skeleton-without-todo-design.md`

## Global Constraints

- Cờ mới chỉ nhận `--example todo`; giá trị lạ trả lỗi. Cờ cũ và hành vi cũ khi dùng `--example todo` không đổi.
- Không xóa Todo khỏi repo template; `evals/` giữ nguyên.
- Bản mặc định không còn chuỗi `todo` (không phân biệt hoa thường) trong file sinh ra, trừ `references/examples/` và `references/add-a-resource.md`. Phạm vi gồm `web/*/src`, `package.json`, `package-lock.json`.
- `project update` không bao giờ xóa file Todo của dự án cũ.
- Không đưa secret vào file sinh ra; file sinh ra nằm cùng commit với nguồn; Conventional Commits.
- Không sửa tay `*.pb.go`, `*_grpc.pb.go`, `*_http.pb.go`, `wire_gen.go` ở repo template; dùng `make api`, `make config`, `make all`. Biến thể `wire_gen.go` trong `scaffold/skeleton/` được sinh bằng `wire` rồi commit.
- Layering theo `CLAUDE.md`: service ↔ biz ↔ data; không đảo mũi tên import.

## Review Focus

1. `--example todo` với tập component không có component dùng Todo (ví dụ chỉ `cronjob`): báo lỗi rõ ràng, không im lặng bỏ qua. Test ở Task 2.
2. `add rest` vào dự án mặc định rồi `add consumer`: không file Todo nào xuất hiện. Test ở Task 2.
3. Dự án cũ (manifest không có khóa `example`) chạy `add`/`update`: coi như `todo`, không xóa và không thay file nào. Test ở Task 2.
4. Mọi tổ hợp component mặc định (kể cả chỉ SPA, chỉ `cronjob`) không chứa chuỗi `todo`. Test ở Task 4 và 5.
5. `archtest` và `go-arch-lint` không fail trên khung rỗng nhưng fail trên fixture sai. Test ở Task 6.
6. Sửa code Todo thật mà không chạy `make harness-examples`: CI fail. Test ở Task 7.

---

### Task 1: Spike go-arch-lint (cổng quyết định)

**Files:**
- Modify: `docs/superpowers/specs/2026-12-19-skeleton-without-todo-design.md` (mục "Bước thử nhanh", ghi kết quả)

**Interfaces:**
- Produces: kết luận từng điểm 1-5 của mục "Bước thử nhanh", và một file `.go-arch-lint.yml` mẫu chạy được, dùng ở Task 6.

- [ ] **Step 1: Sinh một dự án khung tạm.** Chưa có khung, nên dùng bản sao thư mục `internal/{biz,data,service,server}` của repo template trong thư mục scratchpad, thay bằng các package rỗng (mỗi package một `doc.go`), kèm `go.mod`.
- [ ] **Step 2: Chạy năm thử nghiệm** của spec (component rỗng, loại file sinh ra, file không thuộc component, `tool` directive với Go 1.27, import sai và `database/sql` trong `biz`). Ghi lệnh và đầu ra từng thử nghiệm.
- [ ] **Step 3: Ghi kết quả vào spec.** Nếu điểm 1 hoặc 2 thất bại không khắc phục được, sửa mục 3 của spec về phương án "toàn bộ AST trong `archtest`" và báo người dùng trước khi sang Task 6; các task còn lại không phụ thuộc.
- [ ] **Step 4: Commit** `docs: record go-arch-lint spike results`.

### Task 2: Cờ `--example`, manifest và chọn nguồn

**Files:**
- Modify: `main.go` (flag `example` trong `new`, usage), `project.go` (`manifest`, `marshalManifest`, `readManifest`, `newProject`, `addComponents`), `scaffold.go` (`sourcePaths`, `render`), các lời gọi `marshalManifest` trong `project_test.go`
- Test: `main_test.go`, `project_test.go`

**Interfaces:**
- Produces:
  - `type manifest struct { Version int; Components []string; Example string `json:"example,omitempty"` }`, trong đó `Example` nhận `"none"` hoặc `"todo"`.
  - `readManifest` đặt `Example = "todo"` khi khóa `example` vắng (dự án cũ).
  - `func marshalManifest(names []string, example string) ([]byte, error)`.
  - `func sourcePaths(names []string, example string) []string`. Với `"todo"` trả đúng như hàm cũ. Với `"none"` không thêm danh sách `todo`, `todoMigrationFiles`, `internal/data/temporal.go`, `internal/data/todo_reminder.go`, và lấy file hạ tầng thay cho các file Todo của `catalog`.
  - `var skeletonVariants map[string]string`: đường dẫn đích → nguồn trong `scaffold/skeleton/`; `render` thay nội dung khi example là `"none"`, theo cách `oauth2DisabledSource` đang làm.
  - `func newProject(directory, module string, names []string, example string) error`.
  - `func validateExample(example string, names []string) error`: `""` và `"none"` hợp lệ; `"todo"` yêu cầu ít nhất một trong `rest`, `grpc`, `consumer`, `worker`, `frontend*`; còn lại lỗi `unknown example %q`.

- [ ] **Step 1: Viết test fail** trong `project_test.go`:
  - `TestSourcePathsTodoMatchesLegacy`: với từng tổ hợp trong `{rest}`, `{grpc}`, `{rest,consumer,worker}`, `{frontend-react}`, `{rest,oauth2}`, `sourcePaths(names, "todo")` bằng bản chụp golden của `sourcePaths` cũ (chụp trước khi sửa, đặt trong test dưới dạng slice).
  - `TestSourcePathsNoneOmitsTodo`: với `"none"` không phần tử nào bắt đầu bằng `api/todo`, `internal/biz/todo`, `deploy/migrations`, `internal/data/ent`, và không chứa `scaffold/configs/todo.yaml`.
  - `TestValidateExample`: `("", {rest})` nil; `("todo", {cronjob})` lỗi chứa `component`; `("x", {rest})` lỗi `unknown example "x"`.
  - `TestAddKeepsNoneProjectTodoFree`: `new --components rest` mặc định rồi `add consumer`; không file nào có `todo` trong đường dẫn.
  - `TestLegacyManifestIsTodo`: manifest chỉ có `version`, `components` cho `Example == "todo"` và `add` không thay đổi file Todo hiện có.
- [ ] **Step 2: Chạy** `go test -run 'TestSourcePaths|TestValidateExample|TestAddKeeps|TestLegacyManifest' .` và xác nhận fail do chưa biên dịch.
- [ ] **Step 3: Cài đặt** các chữ ký trên. `sourcePaths` tách thành phần dùng chung và phần Todo; `addComponents` đọc `state.Example` để chọn nguồn và không tự thêm `todoMigrationFiles` khi `"none"`. Cập nhật mọi nơi gọi `marshalManifest` và `newProject`. `usage` trong `main.go` thêm dòng `--example todo`.
- [ ] **Step 4: Chạy** `go test .` (trừ smoke) và xác nhận pass: `go test -run 'Test[^S]' .`.
- [ ] **Step 5: Commit** `feat: add --example flag and manifest field`.

### Task 3: Khung Go: server và wiring

**Files:**
- Create: `scaffold/skeleton/` chứa biến thể của mọi file Go trong `catalog` và `base` đang chứa `Todo`. Danh sách xác định ở Step 1; tối thiểu: `internal/server/{http,grpc,kafka,temporal,oauth2}.go`, `cmd/server/apps.go`, `cmd/server/components/*/{wire.go,wire_gen.go}`, `cmd/server/{wire.go,wire_gen.go}`
- Modify: `scaffold.go` (điền `skeletonVariants`)
- Test: `skeleton_test.go` (mới, ở gốc repo)

**Interfaces:**
- Consumes: `skeletonVariants`, `newProject(..., "none")` từ Task 2.
- Produces: dự án mặc định với `rest`, `grpc`, `consumer`, `worker`, `cronjob` biên dịch được; các server đăng ký danh sách service/handler/workflow rỗng; `oauth2.go` biến thể không có scope Todo (scope do dự án định nghĩa).

- [ ] **Step 1: Viết test fail** `TestSkeletonBuilds` trong `skeleton_test.go`: sinh vào `t.TempDir()` với `--components rest,grpc,consumer,worker,cronjob,oauth2`, mặc định `none`, rồi chạy `go build ./...` và `go vet ./...`. Thêm `TestSkeletonHasNoTodo`: duyệt mọi file của dự án sinh ra và fail nếu tên file hoặc nội dung chứa `todo` (không phân biệt hoa thường). Danh sách ngoại lệ là hằng `allowTodoUnder = []string{"references/examples/", "references/add-a-resource.md"}`.
- [ ] **Step 2: Chạy** `go test -run TestSkeleton .` và xác nhận fail kèm danh sách file còn Todo; danh sách này là việc cần làm của Step 3.
- [ ] **Step 3: Viết các biến thể** theo danh sách của Step 2. Quy ước: giữ nguyên chữ ký hàm công khai và `ProviderSet`; thay phần đăng ký Todo bằng danh sách rỗng có chú thích một dòng chỉ chỗ thêm service. `kafka.go` và `temporal.go` dựng server từ `internal/transport/...` mà không đăng ký handler. Sinh `wire_gen.go` bằng `wire` trong thư mục biến thể rồi commit.
- [ ] **Step 4: Chạy** `go test -run TestSkeleton .` và xác nhận pass.
- [ ] **Step 5: Commit** `feat: add Todo-free server and wiring skeleton`.

### Task 4: Khung dữ liệu, API rỗng, cấu hình và tài liệu sinh ra

**Files:**
- Create: `scaffold/skeleton/` cho `internal/data/{data.go,providers.go}`, `scaffold/skeleton/api/.gitkeep`, `scaffold/skeleton/internal/data/ent/schema/mixin.go`, `scaffold/skeleton/README.md`, `scaffold/skeleton/configs/*.yaml`, `scaffold/skeleton/.gitlab-ci.yml`, `scaffold/skeleton/compose.yaml`
- Modify: `scaffold.go`, `project.go` (sinh proto khi `api/` rỗng), `compose.go` (biến `TODO_*` đổi tên theo tên module)
- Test: `skeleton_test.go`

**Interfaces:**
- Consumes: Task 3.
- Produces: `*Data` chứa các client dùng chung (DB, Kafka, Temporal) theo config; cấu hình ent và Atlas không có schema và không có migration; `make api` thành công khi không có proto; README, compose và CI của bản mặc định không có Todo; biến môi trường đặt tên theo `strings.ToUpper(path.Base(module))`.

- [ ] **Step 1: Viết test fail** thêm vào `skeleton_test.go`: `TestSkeletonMakeAPIWithoutProto` chạy `make api` trong dự án sinh ra và kỳ vọng exit 0; `TestSkeletonComposeAndCI` kiểm tra `compose.yaml` và `.gitlab-ci.yml` không có `todo` và `.gitlab-ci.yml` không có job `mysql-outbox`.
- [ ] **Step 2: Chạy** và xác nhận fail.
- [ ] **Step 3: Cài đặt.** Nếu ent không chạy với schema rỗng, báo người dùng chọn phương án thay (spec mục "quyết định của tôi" số 2); không tự đổi thiết kế. `generateProtos` bỏ qua phần `api` khi không có proto.
- [ ] **Step 4: Chạy** `go test -run TestSkeleton .` và xác nhận pass; chạy lại Task 3 test để chắc không hồi quy.
- [ ] **Step 5: Commit** `feat: add Todo-free data layer and generated docs`.

### Task 5: SPA giới thiệu và tách phần dùng chung của Todo

**Files:**
- Create: `scaffold/skeleton/web/{frontend,frontend-react,frontend-vue}/` (`package.json`, `package-lock.json`, `index.html`, `src/*`)
- Modify: `scaffold.go` (tách `frontendShared` thành `frontendCore` và `frontendTodo`: `web/todo.css`, `web/todos.ts`, `web/list-page.ts`, `clients/typescript`, `web/.lint/pagination.test.mjs`, `.github/workflows/frontend-contract.yml`), `internal/server/spa.go` biến thể trong `scaffold/skeleton/`
- Test: `skeleton_test.go`

**Interfaces:**
- Produces: mỗi SPA mặc định build được (`npm ci && npm run build`) và hiển thị trang giới thiệu Go-fullstack tĩnh, không gọi API; `spa.go` biến thể không có `FRONTEND_TODO_API`.

- [ ] **Step 1: Viết test fail** `TestFrontendSkeleton`: với từng `frontend`, `frontend-react`, `frontend-vue` sinh dự án mặc định, kiểm tra không có `todo` trong `web/` (cả tên gói trong lock file), và rằng `web/<name>/src` không import `todos`. Test có đánh dấu `testing.Short()` bỏ qua phần `npm` để chạy nhanh.
- [ ] **Step 2: Chạy** và xác nhận fail.
- [ ] **Step 3: Cài đặt** ba trang giới thiệu (tên dự án, mô tả stack và đường dẫn tài liệu; nội dung do builder viết) và tách danh sách theo chữ ký trên. `addComponents` dùng `frontendCore` cho dự án `none` và `frontendCore + frontendTodo` cho `todo`.
- [ ] **Step 4: Chạy** `go test -run TestFrontendSkeleton .` rồi build thử từng SPA bằng `npm --prefix web/<name> ci && npm --prefix web/<name> run build` trong dự án sinh ra, và xác nhận pass.
- [ ] **Step 5: Commit** `feat: add intro SPAs for the default project`.

### Task 6: Hàng rào kiến trúc trong dự án sinh ra

**Files:**
- Create: `scaffold/.go-arch-lint.yml`, `scaffold/internal/archtest/{archtest_test.go,testdata/}`, các fixture sai trong `testdata/`
- Modify: `scaffold.go` (thêm vào `base`), `scaffold/Makefile` (`lint-arch`), `scaffold/.gitlab-ci.yml` (job chạy `go run github.com/fe3dback/go-arch-lint@v1.19.3 check`); không thêm `tool` directive vào `go.mod` của dự án sinh ra (spike: kéo 41 dòng indirect)
- Test: `archtest_test.go` bên trong template, cộng `skeleton_test.go`

**Interfaces:**
- Consumes: kết quả Task 1 và khung từ Task 3-4.
- Produces:
  - `.go-arch-lint.yml`: component `biz`, `data`, `service`, `server`, `cmd`; `biz` không import `data`, `service`, `server`, `entgo.io/ent`; `service` không import `data`, `server`; `data` không import `service`, `server`; loại `ent`, `*.pb.go`, `wire_gen.go`.
  - `archtest`: `func TestBizImportsAPIOnlyForErrorReasons(t *testing.T)`, `func TestRepoConstructorsReturnBizInterface(t *testing.T)`, `func TestNoBackgroundContext(t *testing.T)`, `func TestDataExportsNoEntTypes(t *testing.T)`, `func TestEachLayerHasProviderSet(t *testing.T)`, `func TestBizDoesNotImportDatabaseSQL(t *testing.T)` (go-arch-lint luôn cho phép thư viện chuẩn nên luật này nằm ở đây). Regex loại file sinh ra phải có dạng `^.*/internal/data/ent/.*$` (regex neo `^internal/...` không khớp, xem kết quả spike trong spec). Mỗi test log số file đã quét.

- [ ] **Step 1: Viết test fail.** Trong `testdata/` đặt các fixture sai (biz import DTO không phải enum, `NewXRepo` trả struct, `context.Background()` trong service, hàm exported của data trả kiểu ent, thiếu `ProviderSet`). Mỗi test của `archtest` chạy trên fixture và kỳ vọng báo lỗi, đồng thời trên cây thật kỳ vọng sạch. Thêm `TestArchLintFailsOnBadImport` trong `skeleton_test.go`: chèn một import `.../internal/data` vào file của `biz` trong dự án sinh ra và kỳ vọng `go run github.com/fe3dback/go-arch-lint@v1.19.3 check` trả mã khác 0; bỏ chèn thì mã 0.
- [ ] **Step 2: Chạy** và xác nhận fail.
- [ ] **Step 3: Cài đặt** theo chữ ký trên. `archtest` dùng `go/parser` như `evals/project-implementer/boundaries_test.go` (tham khảo cách theo dõi alias của `api`). Gắn vào hook: thiết kế riêng cho `commit-gate.sh` theo working tree, hoặc bỏ phần hook và chỉ chạy ở CI nếu tool cần working tree (ghi lựa chọn vào spec).
- [ ] **Step 4: Chạy** `go test ./internal/archtest/...` và `go test -run 'TestArchLint|TestSkeleton' .` rồi xác nhận pass.
- [ ] **Step 5: Commit** `feat: add architecture guards to generated projects`.

### Task 7: Mẫu trong harness và kiểm tra lệch

**Files:**
- Create: `scripts/harness_examples.go` (lệnh `go run` được gọi bởi `make harness-examples`), `scaffold/agent-harness/.claude/agent-harness/references/examples/todo/` và `.agents/references/examples/todo/` (sinh ra), hai file `add-a-resource.md`
- Modify: `Makefile` (`harness-examples`), `.github/workflows/go.yml` (job kiểm tra lệch)
- Test: `scripts/harness_examples_test.go`

**Interfaces:**
- Produces: `func exampleSources() []string` trả danh sách tường minh các file Todo dùng làm mẫu (proto, `internal/{biz,data,service}/todo*.go`, test, publisher, workflow); `func renderExample(name string, content []byte) (target string, out []byte)` đổi `.go` thành `.go.txt` và thay `github.com/viktorngo/go-fullstack` bằng `example.com/your-module`. Lệnh `go run ./scripts harness_examples --check` thoát mã 1 khi thư mục mẫu lệch nguồn.
- `add-a-resource.md` bám checklist trong `CLAUDE.md` và chỉ trỏ tới file có trong `examples/`.

- [ ] **Step 1: Viết test fail:** `TestRenderExample` (`internal/biz/todo.go` thành `internal/biz/todo.go.txt`, module được thay), `TestExamplesNotDrifted` (chạy `--check` trên cây hiện tại, kỳ vọng mã 0 sau khi sinh và mã 1 sau khi sửa một dòng trong `internal/biz/todo.go` trong thư mục tạm), `TestExampleReferencesResolve` (mọi đường dẫn trong `add-a-resource.md` tồn tại).
- [ ] **Step 2: Chạy** và xác nhận fail.
- [ ] **Step 3: Cài đặt** script và chạy `make harness-examples` để sinh thư mục mẫu cho cả hai harness; `template.go` đã nhúng `scaffold/agent-harness` nên mẫu đi theo harness. Thêm vào `go.yml` job `harness-examples-check` chạy `go run ./scripts harness_examples --check`, và một bước sinh dự án `--example todo`, đảo đổi tên `.go.txt` trong `references/examples/` và so sánh với file của dự án đó.
- [ ] **Step 4: Chạy** `go test ./scripts/...` và `make harness-examples && git diff --exit-code` rồi xác nhận pass.
- [ ] **Step 5: Commit** `feat: ship Todo reference examples in the agent harness`.

### Task 8: Smoke test, tài liệu và `project update`

**Files:**
- Modify: `smoke_test.go`, `smoke_frontend_test.go` (dùng `--example todo` cho ca hiện có; thêm ca mặc định), `README.md`, `docs/cli.md`, `project_update_test.go`, `scaffold/README.md`
- Test: các file trên

**Interfaces:**
- Consumes: mọi task trước.

- [ ] **Step 1: Viết test fail:** `TestSmokeSkeleton` (trong `smoke_test.go`) sinh dự án mặc định với `rest,grpc,consumer,worker`, chạy `go build ./...` và `go test ./...` trong dự án sinh ra, kỳ vọng pass; `TestUpdateKeepsLegacyTodoProject` (`project_update_test.go`) cho dự án cũ có manifest không khóa `example`, chạy `update`, kỳ vọng không file Todo nào bị xóa hay đổi.
- [ ] **Step 2: Chạy** và xác nhận fail ở ca mặc định (ca cũ phải dùng `--example todo` để vẫn pass).
- [ ] **Step 3: Cập nhật** các ca smoke hiện có để gọi `new ... --example todo`; viết tài liệu cờ mới trong `README.md` và `docs/cli.md`.
- [ ] **Step 4: Chạy** `go test ./...` (cần Docker cho smoke) và xác nhận toàn bộ pass. Nếu môi trường không có Docker, chạy `go test -short ./...` và ghi rõ phần smoke chưa chạy.
- [ ] **Step 5: Commit** `test: cover Todo-free default and --example todo in smoke tests`.

---

## Self-review

- **Độ phủ spec:** mục 1 (khung) là Task 3-5; mục 2 (cờ) là Task 2; mục 3 (hàng rào) là Task 1 và 6; mục 4 (mẫu harness) là Task 7; mục 5 (test, tài liệu) là Task 8. Các quyết định số 1-7 được phủ: 1 ở Task 2-3, 2-3 ở Task 4, 4 ở Task 6, 5 ở Task 7, 6 ở Task 2 và 5, 7 ở Task 2 và 8.
- **Chữ ký nhất quán:** `sourcePaths(names, example)`, `newProject(..., example)`, `marshalManifest(names, example)` và `Example` nhận `"none"`/`"todo"` dùng thống nhất giữa Task 2-8.
- **Điều tôi chưa kiểm chứng:** danh sách đầy đủ file Go chứa Todo (Task 3 tạo nó bằng test fail), khả năng ent chạy với schema rỗng (Task 4), toàn bộ hành vi của `go-arch-lint` (Task 1), và nội dung `commit-gate.sh` ở phần chạy lint (Task 6).
