# Một frontend cho mỗi project — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Mỗi project có tối đa một frontend nằm trọn trong `web/`, và mọi project mới đều có Agent Harness Kit.

**Architecture:** CLI bỏ harness khỏi danh mục và luôn cài kit khi `new`; ba component frontend loại trừ nhau. File của `web/` được ghép từ bốn lớp: base, framework, Order chung, Order theo framework; lớp sau thay lớp trước theo từng file. Bên ngoài `web/`, mọi thứ (mode, Compose, Docker, Make, CI) chỉ biết tên `frontend`.

**Tech Stack:** Go (CLI, test), Kratos v3, Vite 7.3.8, Vitest 5.1.2, TypeScript 5.9.3, React 19.2.9, Vue 3.5.47, ESLint 10.16.0, `@hey-api/openapi-ts` 0.99.0, Docker Compose, GitHub Actions.

**Spec:** [2026-12-26-single-frontend-design.md](../specs/2026-12-26-single-frontend-design.md)

## Global Constraints

- Làm trên nhánh `feat/single-frontend`, mỗi task ít nhất một commit theo Conventional Commits. Commit đầu tiên là `docs:` gồm spec và plan này. Không push.
- Mỗi commit phải qua `go vet ./...` và `go test ./...` ở gốc repo. File generated đi cùng commit với nguồn của nó.
- Không sửa tay file generated: `wire_gen.go.tmpl`, `*.pb.go.tmpl`, `openapi.yaml`, `src/api/generated/`.
- `scaffold/base` và `scaffold/frontend` không nhắc Order; chỉ `scaffold/base/compose.yaml` được nhắc todo.
- Tên component: `frontend-react` "React SPA", `frontend-vue` "Vue SPA", `frontend-vanilla` "Vanilla TypeScript SPA". Không còn `frontend`, `agent-harness`, `agent-harness-claude-code`, `agent-harness-codex`.
- `.boilerplate.json` có `version: 3` cho cả hai ví dụ; version 1 và 2 bị từ chối, lỗi chỉ dẫn dùng CLI v0.2.0.
- `add` không bao giờ ghi đè file của người dùng: trùng file là lỗi và không ghi gì. `add` và `update` không chạm file của kit.
- Dockerfile: stage cuối vẫn là `backend`, giữ nguyên dòng `FROM runtime AS migration`.
- npm ghim đúng phiên bản kèm lock. `@vitejs/plugin-react` ghim **5.2.0** (bản 6 đòi Vite 8).
- Không làm: đường nâng cấp project cũ, lệnh đổi framework, cài sẵn Tailwind/shadcn/router/state, đổi giao diện hay nghiệp vụ Order, sửa `demos/`, sửa spec và plan cũ, phát hành.
- Khi grep trong zsh, đặt glob trong dấu nháy.

## Review Focus

1. Người dùng đã có `web/package.json` riêng rồi chạy `add frontend-react`: báo lỗi trùng file, cây thư mục không đổi. (Task 5)
2. Gõ qua pipe `frontend-vue` ở menu `add` khi đã có React: báo project đã có React, không báo nhầm "already installed". (Task 2)
3. Người dùng bấm Ctrl+C ở bước chọn frontend: hủy cả lệnh, không trả về component đã chọn ở bước 1. (Task 3)
4. `make client-ts` chạy lần đầu khi chưa có `web/node_modules`: tự cài rồi mới sinh SDK. (Task 6)
5. Dev proxy chỉ chuyển `/v1` và `/v1/...`, không chuyển `/v1foo`; `FRONTEND_API` thay được đích. (Task 5)

## Cấu trúc file nguồn

```
scaffold/base/web/                        chung mọi framework
  tsconfig.json  eslint.config.mjs  openapi-ts.config.mjs
  src/main.test.ts  src/api/config.ts
scaffold/frontend/<react|vue|vanilla>/    gốc = web/
  package.json  package-lock.json  index.html  vite.config.ts  src/main.ts(x)
  (react) tsconfig.json
  (vue)   eslint.config.mjs  src/App.vue
scaffold/examples/order/web/              Order chung
  src/main.test.ts  src/order.css  src/api/{orders.ts,orders.test.ts,generated/}
  src/lib/{order-view.ts,order-view.test.ts}
scaffold/examples/order/frontend/<fw>/    Order theo framework, gốc = web/
  index.html  src/main.ts(x)  src/pages/  (vue) src/App.vue
```

---

### Task 1: Harness có trong mọi project mới, manifest version 3

**Files:**
- Modify: `internal/project/scaffold.go` (hằng harness l.21-37, `catalog`, `sourcePaths`), `internal/project/project.go` (`manifestVersion`, `marshalManifest`, `readManifest`, `newProject`, `addComponents`), `internal/project/commands.go` (`ParseNames`), `internal/cli/cli.go` (`usage`)
- Delete: `internal/project/harness.go`
- Modify: `scaffold/agent-harness/.claude/agent-harness/hooks/session-context.sh:14`, `evals/workspace.py:22`, `evals/workflow/eval.py:205`, `README.md` (mục "Update a project created before this layout")
- Test: `internal/project/harness_test.go`, `project_test.go`, `project_update_test.go`, `compose_test.go`, `skeleton_test.go`, `smoke_test.go`, `internal/cli/cli_test.go`

**Interfaces:**
- Produces: `const manifestVersion = 3`; `marshalManifest(names []string, example string) ([]byte, error)` giữ chữ ký; `var harnessPaths = []string{"CLAUDE.md", ".claude"}`, chỉ `newProject` thêm vào danh sách render; helper test `readTree(t *testing.T, dir string) map[string][]byte` (tách từ `TestAddOnOrderProjectMatchesNew`, bỏ qua `.boilerplate.json`).

- [ ] **Step 1: Viết test hỏng** trong `harness_test.go` và `project_test.go`

```go
func TestEveryNewProjectHasHarness(t *testing.T) {
	want, err := layerFiles(templateFiles, agentHarnessSource, ".claude", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, example := range []string{exampleNone, exampleOrder} {
		for _, names := range [][]string{{"rest"}, {"rest", "grpc", "consumer"}} {
			dir := filepath.Join(t.TempDir(), "service")
			if err := newProject(testPins, dir, "example.com/service", names, example); err != nil {
				t.Fatal(err)
			}
			tree := readTree(t, dir)
			for name := range want {
				if _, ok := tree[name]; !ok {
					t.Errorf("%s %v: missing %s", example, names, name)
				}
			}
			if _, ok := tree["CLAUDE.md"]; !ok {
				t.Errorf("%s %v: missing CLAUDE.md", example, names)
			}
			if state := readFile(t, dir, manifestName); strings.Contains(state, "harness") || !strings.Contains(state, `"version": 3`) {
				t.Errorf("manifest:\n%s", state)
			}
		}
	}
}
```

  (Chỉnh chuỗi `"version": 3` theo cách `marshalManifest` đang định dạng.) Thêm:
  - `TestAddLeavesHarnessAlone`: tạo project `rest`, ghi `CLAUDE.md` thành `"mine\n"` và xóa `.claude/settings.json`; sau `addComponents(…, {"grpc"})` thì `CLAUDE.md` vẫn là `"mine\n"` và `settings.json` vẫn không có.
  - `TestParseNamesRejectsHarness`: với `agent-harness` và `agent-harness-claude-code`, lỗi đúng bằng `the agent harness is part of every new project; remove "agent-harness" from the component list` (tên trong ngoặc kép là tên người dùng gõ).
  - `TestOldManifestRejected`: manifest version 1 và 2 cho lỗi chứa `.boilerplate.json was created by an older go-fullstack version; use go-fullstack v0.2.0 for this project` với `add`, `list` và `update`; version 4 vẫn cho lỗi `unsupported`.

- [ ] **Step 2: Chạy** `go test ./internal/project -run 'Harness|OldManifest' -count=1`. Expected: FAIL.
- [ ] **Step 3: Cài đặt.** Bỏ harness khỏi `catalog`, `sourcePaths` và phần codex; `newProject` render thêm `harnessPaths`; xóa `harness.go` cùng lời gọi trong `addComponents`; các hằng mà test còn dùng chuyển vào file test.
- [ ] **Step 4: Dọn test cũ.** Xóa `TestRetiredCodexComponent`, `TestAddRetiredCodexComponent`, `TestAddAgentHarness`, `TestMergeHarnessSettings`, `TestAddHarnessMergesSettings`, `TestUpgradeGuideNamesEveryRecordedKit` và phần thông báo import trong `TestHarnessClaudeMD`. `writeHarness` render `harnessPaths`. Manifest trong các test khác lên version 3; test chỉ để chứng minh project v1/v2 còn chạy thì xóa.
- [ ] **Step 5: Sửa phần dùng component harness.** Bỏ bộ lọc `agent-harness*` trong hook, bỏ `agent-harness` khỏi hai file evals và `usage`. Mục README trên còn một ghi chú ngắn: muốn lấy kit mới thì tạo project tạm bằng CLI mới rồi chép `.claude/`.
- [ ] **Step 6: Chạy** `go vet ./... && go vet -tags boilerplate_e2e ./... && go test ./...` và lệnh test evals mà job `Build` trong `.github/workflows/go.yml` đang chạy. Expected: PASS.
- [ ] **Step 7: Commit** `feat(cli)!: install the agent harness in every new project`

---

### Task 2: Mỗi project tối đa một frontend

**Files:**
- Rename: `scaffold/base/web/frontend` → `frontend-vanilla`; `scaffold/examples/order/web/frontend` → `frontend-vanilla` (cùng tên trong `package.json`, lock, Dockerfile, Makefile, compose, CI, embed)
- Modify: `internal/project/{scaffold,commands,project,compose}.go`, `internal/cli/cli.go:165-186`, `Makefile`, `scripts/example_order.go`
- Test: `internal/project/{project,skeleton,scaffold_overlay,compose}_test.go`, `internal/cli/cli_test.go`, `scripts/example_order_test.go`

**Interfaces:**
- Consumes: `readTree`, manifest version 3 (Task 1).
- Produces: `Component{Name, Description string; Frontend bool}`; `frontendOf(names []string) string` (tên frontend trong danh sách, hoặc `""`); `exampleOrderArgs(dir, frontend string) []string`; `materializeOrder(root, dir, frontend string, stdout io.Writer) error`; `make test-skeleton|example-order|skeleton-generated FRONTEND=react|vue|vanilla`, mặc định `react`.

- [ ] **Step 1: Viết test hỏng** `TestOneFrontendPerProject` với các ca sau; lỗi so khớp toàn văn:

| Ca | Kết quả |
|---|---|
| `new` với `rest,frontend-react,frontend-vue` | `a project has one frontend; choose one of frontend-react, frontend-vue`; thư mục không được tạo |
| `new` với `frontend-react,frontend-react` | thành công, manifest có một `frontend-react` |
| `Add(…, {"frontend-vue"}, …)` khi có React | `frontend-react is already installed and a project has one frontend; frontend-vue cannot be added`; `readTree` và manifest không đổi |
| `Add(…, {"frontend-react"}, …)` khi có React | không lỗi, `readTree` không đổi |
| `ParseNames({"frontend"})` | `unknown component "frontend"; choose frontend-react, frontend-vue or frontend-vanilla` |
| manifest ghi tay có hai frontend | `list` và `add` báo lỗi nêu cả hai tên |

  Trong `cli_test.go`, đổi `TestAddMenuOffersOnlyMissingComponents` thành bảng, manifest `{"version":3,"components":["rest","frontend-react"],"example":"none"}`:

```go
for input, want := range map[string]string{
	"rest\n":         "rest is already installed",
	"frontend-vue\n": "frontend-react is already installed and a project has one frontend; frontend-vue cannot be added",
} { /* chạy Run(add) qua pipe như test cũ */ }
// menu có "  cronjob " và không có "  frontend-" nào
```

- [ ] **Step 2: Chạy** `go test ./internal/project ./internal/cli -run 'OneFrontend|AddMenu' -count=1`. Expected: FAIL.
- [ ] **Step 3: Cài đặt.** Quy tắc một frontend nằm trong `validateComponentDependencies` và được `readManifest` gọi lại. `Add` lọc danh sách đưa cho `Chooser`: bỏ component đã cài, và bỏ mọi frontend nếu đã có một. Sau khi có tên, `Add` kiểm tra xung đột frontend trước, rồi mới kiểm tra "already installed" cho tên đến từ `Chooser`; xóa phần kiểm tra đó trong `choose`.
- [ ] **Step 4: Tham số `FRONTEND`.** `scripts/example_order.go` có usage `example_order materialize <dir> [react|vue|vanilla]`, giá trị khác bị từ chối. `TestExampleOrderArgs` so chính xác chuỗi tham số cho mặc định và cho `vue`. `exampleOrderComponents` còn các component không phải frontend.
- [ ] **Step 5: Tách test đang chọn cả ba frontend** (`newFrontendSkeleton`, `TestRenderComposeServiceSelection`, `TestSourcePathsOrderMatchesLegacy`, `TestOverlayFilesAreSelected`, bộ test drift) thành một lượt cho mỗi frontend. `newFrontendSkeleton(t, name string)` nhận đúng một tên. Xóa `TestAddReactAndVueToExistingFrontend`. Job `example-order` trong `go.yml` tạm chạy với React để CI không hỏng; ma trận đầy đủ ở Task 9.
- [ ] **Step 6: Chạy** `go test ./...` và `make example-order FRONTEND=vue DIR=<thư mục mới>`. Expected: PASS; manifest của project có đúng một frontend.
- [ ] **Step 7: Commit** `feat(cli)!: allow one frontend per project`

---

### Task 3: Menu hai bước

**Files:**
- Modify: `internal/cli/cli.go` (`choose`)
- Test: `internal/cli/cli_test.go`

**Interfaces:**
- Consumes: `project.Component.Frontend` (Task 2).
- Produces: `selectComponents(keys *bufio.Reader, out io.Writer, items []project.Component) ([]string, error)`. `choose` chỉ còn bật raw mode rồi gọi hàm này.

Quy tắc chỉ dựa vào `items`, nên `new` và `add` dùng chung:
- Không có mục ngoài frontend: bỏ bước 1. Không có frontend: bỏ bước 2, và bước 1 cần ít nhất một mục.
- Có cả hai: bước 1 được để trống. Bước 2 có thêm dòng `none` ở đầu chỉ khi bước 1 đã chọn gì đó. Con trỏ bắt đầu ở dòng đầu.

- [ ] **Step 1: Viết test hỏng**

```go
func TestSelectComponents(t *testing.T) {
	rest := project.Component{Name: "rest"}
	grpc := project.Component{Name: "grpc"}
	react := project.Component{Name: "frontend-react", Frontend: true}
	vue := project.Component{Name: "frontend-vue", Frontend: true}
	all := []project.Component{rest, grpc, react, vue}
	for name, test := range map[string]struct {
		items []project.Component
		keys  string
		want  []string
		err   string
	}{
		"component and frontend":    {all, " \rj\r", []string{"rest", "frontend-react"}, ""},
		"component without a UI":    {all, " \r\r", []string{"rest"}, ""},
		"frontend only":             {all, "\rj\r", []string{"frontend-vue"}, ""},
		"arrow keys":                {all, "\x1b[B \r\x1b[B\x1b[B\r", []string{"grpc", "frontend-vue"}, ""},
		"frontend installed":        {[]project.Component{rest, grpc}, "\r \r", []string{"rest"}, ""},
		"only frontend missing":     {[]project.Component{react, vue}, "\r", []string{"frontend-react"}, ""},
		"cancel in the first step":  {all, " \x03", nil, "selection canceled"},
		"cancel in the second step": {all, " \r\x03", nil, "selection canceled"},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			got, err := selectComponents(bufio.NewReader(strings.NewReader(test.keys)), &out, test.items)
			if (err == nil) != (test.err == "") || (err != nil && err.Error() != test.err) {
				t.Fatalf("error %v, want %q", err, test.err)
			}
			if !slices.Equal(got, test.want) {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}
```

  Thêm `TestSelectComponentsText`: với phím `" \r\r"`, output chứa `Select components with ↑/↓, Space to toggle, Enter to confirm.` rồi `Select a frontend with ↑/↓, Enter to confirm.` và một dòng `none`; phần in trước tiêu đề thứ hai không chứa `frontend-`. Với phím `"\r\r"`, output không có `none`.

- [ ] **Step 2: Chạy** `go test ./internal/cli -run SelectComponents -count=1`. Expected: FAIL, `undefined: selectComponents`.
- [ ] **Step 3: Cài đặt.** Một vòng đọc phím dùng chung cho hai bước (tham số: tiêu đề, danh sách, chọn nhiều hay chọn một, có bắt buộc chọn không). Bước chọn một không vẽ ô `[ ]`.
- [ ] **Step 4: Chạy lại**; Expected: PASS. Chạy `go run . new <thư mục mới>` trong terminal thật, chọn `rest` rồi React. Expected: `Created <dir> with rest, frontend-react`.
- [ ] **Step 5: Commit** `feat(cli): choose the frontend in its own menu step`

---

### Task 4: Tên `frontend` bên ngoài `web/`

**Files:**
- Modify: `internal/project/scaffold.go` (`render`), `internal/project/project.go` (`defaults.go`), `internal/project/compose.go:120-215`, `scaffold/base/compose.yaml`, README của skeleton và Order (phần chạy frontend)
- Delete: `scaffold/examples/order/internal/server/spa.go.tmpl`, `spa_test.go.tmpl`
- Test: `internal/project/{compose,project,skeleton,skeleton_drift,smoke_frontend}_test.go`

**Interfaces:**
- Consumes: `isFrontendComponent`, `frontendOf` (Task 2).
- Produces: `processName(component string) string` trả `frontend` cho cả ba frontend, còn lại giữ nguyên. Mode `server frontend`, file `cmd/server/frontend_mode.go`, service Compose `frontend`, biến cổng `<PREFIX>_FRONTEND_PORT`, biến API `FRONTEND_API`.

- [ ] **Step 1: Viết test hỏng** `TestFrontendProcessName`, chạy cho cả ba framework và cả hai ví dụ, chọn `rest` + frontend:
  - có `cmd/server/frontend_mode.go`, không có file nào khớp `cmd/server/frontend_*_mode.go`;
  - Compose có service `frontend`, cổng `127.0.0.1:${SERVICE_FRONTEND_PORT:-3000}:3000` (Order: `ORDER_FRONTEND_PORT`), `FRONTEND_API: http://rest:8000`, `depends_on` có `rest`;
  - ngoài dòng `target:`, Compose không chứa `frontend-react`, `frontend-vue`, `frontend-vanilla`; không có `FRONTEND_TODO_API`, `FRONTEND_ORDER_API`;
  - không có `rest`: `FRONTEND_API: ${FRONTEND_API:-http://host.docker.internal:8000}` và `extra_hosts`;
  - project chỉ có frontend: `cmd/server/defaults.go` có mode mặc định `frontend`; project `rest` + frontend giữ mode mặc định `rest`.
- [ ] **Step 2: Chạy** `go test ./internal/project -run FrontendProcessName -count=1`. Expected: FAIL.
- [ ] **Step 3: Cài đặt.** Bỏ bảng `frontendPorts` và bước đổi tên biến theo ví dụ. Dockerfile chưa đổi: đến hết task này, Compose vẫn dùng `target: <component>` và mode vẫn phục vụ `web/<component>/dist`; Task 5 đổi cả hai.
- [ ] **Step 4: Cập nhật** quy tắc drift cho hai file `spa` đã xóa, hai README, và tên service/biến trong `smoke_frontend_test.go`.
- [ ] **Step 5: Chạy** `go vet -tags boilerplate_e2e ./... && go test ./...`. Expected: PASS.
- [ ] **Step 6: Commit** `refactor!: name the SPA process frontend for every framework`

---

### Task 5: Một ứng dụng Vite trong `web/`

**Files:**
- Create: cây nguồn ở mục "Cấu trúc file nguồn", trừ `openapi-ts.config.mjs` (Task 6) và `eslint.config.mjs` (Task 7)
- Move: `scaffold/examples/order/clients/typescript/generated/` → `scaffold/examples/order/web/src/api/generated/`; `scaffold/base/clients/typescript/config.ts` → `scaffold/base/web/src/api/config.ts`
- Delete: `scaffold/{base,examples/order}/clients/`, `scaffold/{base,examples/order}/web/frontend-*`, `scaffold/examples/order/web/list-page.ts`, `scaffold/examples/order/Dockerfile`
- Modify: `scaffold/embed.go`, `internal/project/scaffold.go`, `scaffold/base/{Dockerfile,Makefile,.gitignore,.dockerignore,.go-arch-lint.yml}`, `scaffold/examples/order/Makefile`, `.gitlab-ci.yml` của base và Order
- Test: `internal/project/{scaffold_overlay,skeleton,skeleton_drift,project,smoke_frontend}_test.go`

**Interfaces:**
- Consumes: `processName` (Task 4).
- Produces: `frontendDir = "scaffold/frontend"`; `frontendLayers(framework, example string) []string` (các thư mục nguồn theo thứ tự ưu tiên tăng dần); `frontendFiles(framework, example string) []string` (đường dẫn `web/…`, không gồm `web/openapi-ts.config.mjs`, và với `none` không gồm `web/src/api/config.ts`). `sourcePaths` chọn `config.ts` khi có `rest` và một frontend, hoặc Order có frontend. `export const createClientConfig = <T extends object>(config?: T) => …` trong `config.ts`. Framework là `react`, `vue`, `vanilla`. Make: `frontend`, `test-frontend`; quy tắc cài `web/node_modules/.package-lock.json`.

- [ ] **Step 1: Viết test hỏng**
  - `TestFrontendLayers`: file có ở nhiều lớp thì lấy theo thứ tự Order theo framework, Order chung, framework, base; `none` không đọc lớp Order.
  - `TestProjectHasOnlyItsFramework`, cho ba framework và hai ví dụ: `web/package.json` có `"name": "web"`; dependency của framework khác không có (`react`, `react-dom`, `@vitejs/plugin-react` chỉ ở React; `vue`, `vue-tsc`, `@vitejs/plugin-vue` chỉ ở Vue); không có `.vue` hay `.tsx` ngoài framework của nó; `tsconfig.json` có `jsx` chỉ ở React; không có thư mục `web/frontend*`.
  - `TestBackendOnlyProjectHasNoWeb`: `rest,grpc` không có `web/`; Dockerfile vẫn có đúng hai stage `frontend-build` và `frontend`, stage cuối là `backend`.
  - `TestAddFrontendRefusesUserFiles`: project `rest` có sẵn `web/package.json` với nội dung `{}`; `addComponents(…, {"frontend-react"})` báo lỗi nêu `web/package.json`, `readTree` trước và sau bằng nhau.
  - `TestRootTreeHasNoOrder`, `TestRootTreeHasNoTodo` quét thêm `scaffold/frontend`: `rootTreeDirs = []string{baseDir, frontendDir}`.
  - `TestDevProxy` (cần npm, bỏ qua khi `-short`), cho ba framework. Nạp `web/vite.config.ts` bằng `loadConfigFromFile` của Vite qua một script `node`, rồi kiểm tra `server.proxy` có đúng một khóa là regex: khớp `/v1`, `/v1/items`, `/v1?x=1`; không khớp `/v1foo`, `/src/v1/`. Đích là `http://127.0.0.1:8000`, và là `http://127.0.0.1:9000` khi đặt `FRONTEND_API=http://127.0.0.1:9000`.
- [ ] **Step 2: Chạy** `go test ./internal/project -run 'FrontendLayers|OnlyItsFramework|BackendOnly|RefusesUserFiles|DevProxy' -count=1`. Expected: FAIL.
- [ ] **Step 3: Chuyển nguồn bằng `git mv`** theo cây trên.
  - `package.json`: scripts `dev` = `vite`, `build` = `tsc && vite build` (Vue: `vue-tsc && vite build`), `test` = `vitest run`. React thêm `@vitejs/plugin-react` 5.2.0. Order không có `package.json` riêng. Sinh lock bằng `npm install --package-lock-only`.
  - `vite.config.ts`: `defineConfig` từ `vitest/config`, plugin của framework, `test.environment: 'jsdom'`, cổng 5173, khóa proxy `'^/v1(/|\\?|$)'`.
  - `web/tsconfig.json` ở base không có `jsx`; React có bản riêng với `jsx: react-jsx`; Vue và vanilla dùng bản base. Không dùng `extends`.
  - Order: trang nằm trong `src/pages/` (kể cả `cell.ts` của vanilla), `web/orders.ts` → `src/api/orders.ts`, `web/order-view.ts` → `src/lib/order-view.ts`. Trang gọi thẳng `listOrders(status, pageToken)` và `listInventory(pageToken)`.
  - SDK: `generated/` chuyển nguyên từng byte, vì nó import `../config.js` và đường dẫn tương đối này không đổi. `config.ts` hiện import kiểu từ `generated/`, nên phải viết lại thành hàm generic, giữ nguyên hành vi (`baseUrl: ''`, header `Accept: application/protojson`, `parseAs: 'json' as const`, đổi `Content-Type: application/json` thành `application/protojson` rồi gọi `globalThis.fetch`). File phải qua typecheck cả khi có và chưa có `generated/`.
  - Cho đến Task 6 và 7, `openapi-ts.config.mjs` ở gốc trỏ output và `runtimeConfigPath` vào `web/src/api/`; `web/.lint` lint `web/src/`, với `web/src/api/` là nơi được gọi mạng và import SDK.
- [ ] **Step 4: Chuyển test logic Order sang Vitest**, giữ nguyên tên ca.
  - `src/lib/order-view.test.ts`: 17 ca của `order-view.test.mjs`, trừ "the adapter sends order requests and throws the API error body".
  - `src/api/orders.test.ts`: ca vừa trừ và các ca của `pagination.test.mjs`, trừ ca adapter trả mảng.
- [ ] **Step 5: Đổi phần sinh và phần build.**
  - `embed.go`: thêm pattern chọn lọc cho `frontend/*` (từng file cấu hình và `src`), để `node_modules` và `dist` cục bộ không bị nhúng.
  - Compose dùng `target: frontend`; bỏ ngoại lệ dòng `target:` trong `TestFrontendProcessName`.
  - Dockerfile: `frontend-build` chép `web/package.json` và lock, `npm ci`, `COPY web/ ./`, `npm run build`; stage `frontend` lấy `web/dist`. Bỏ các stage theo framework và `spa-source`. `render` ghi `spa.Mode("web/dist", …)`.
  - Makefile (base và Order): target frontend chỉ có khi tồn tại `web/package.json`. Quy tắc `web/node_modules/.package-lock.json: web/package.json web/package-lock.json` chạy `npm --prefix web ci --no-audit --no-fund` rồi `touch $@`; các target khác phụ thuộc file này.
  - GitLab `frontend-check` chỉ chạy khi có `web/package.json`: test và build trong `web/` (lint thêm ở Task 7). Các file ignore dùng `web/node_modules` và `web/dist`.
- [ ] **Step 6: Sửa test cũ.** `TestFrontendSkeleton` đọc `web/` thay cho `web/<name>/`; chuỗi cấm `fetch(` chỉ áp dụng ngoài `src/api/`. `TestOverlayFilesAreSelected` ánh xạ `examples/order/frontend/<fw>/x` và `frontend/<fw>/x` thành `web/x`. `TestArchLintFailsOnBadImport` tạo thư mục giả ở `web/node_modules/flatted/golang/pkg/flatted`. Bỏ các quy tắc drift của `web/*` và Dockerfile. Xóa `TestFrontendImageCopiesTypeScriptSDK`.
- [ ] **Step 7: Chạy** `go vet -tags boilerplate_e2e ./... && go test ./...`; sau đó với mỗi framework, `make example-order FRONTEND=<fw> DIR=<mới>` rồi trong project `make frontend test-frontend`. Expected: PASS, có `web/dist/index.html`.
- [ ] **Step 8: Commit** `refactor!: keep the frontend and its SDK as one Vite app in web/`

---

### Task 6: `make client-ts` chạy từ `web/`

**Files:**
- Move: `scaffold/base/openapi-ts.config.mjs` → `scaffold/base/web/openapi-ts.config.mjs`
- Modify: `internal/project/scaffold.go`, `scaffold/embed.go`, hai Makefile, `frontend-contract.yml`, ba `package.json` và lock
- Test: `internal/project/{project,skeleton,scaffold_overlay,smoke_frontend}_test.go`

**Interfaces:**
- Consumes: `frontendFiles`, `config.ts`, quy tắc cài npm (Task 5).
- Produces: `sourcePaths` chọn `web/openapi-ts.config.mjs` khi và chỉ khi có `rest` và một frontend.

- [ ] **Step 1: Viết test hỏng**
  - `TestRestAndFrontendInEitherOrder`, cho hai ví dụ và ba framework: `new rest` rồi `add` frontend, `new` frontend rồi `add rest`, và `new` cả hai cho `readTree` giống nhau, trừ `cmd/server/defaults.go`: `add` không đổi mode mặc định của project có sẵn.
  - `TestAddRestKeepsUserAPIConfig`: Order chỉ có frontend; ghi `// mine` vào cuối `web/src/api/config.ts`; `add rest` thành công, file giữ nguyên, và `web/` chỉ có thêm `openapi-ts.config.mjs`.
  - `TestClientTSOnlyWithRestAndFrontend`: `rest` một mình và frontend một mình không có `web/openapi-ts.config.mjs`; `make -n client-ts` ở đó báo không có target; không project nào có `clients/` hay `openapi-ts.config.mjs` ở gốc.
  - `TestClientTSGeneratesForNewProto` (cần npm và Buf, bỏ qua khi `-short`), cho ba framework: project `none` có `rest`, thêm proto mẫu như `addSmokeGreeter`, **không** cài npm trước, chạy `make client-ts`. Expected: có `web/src/api/generated/sdk.gen.ts` và `web/node_modules`; sau đó `npm --prefix web run build` và `npm --prefix web test` đạt.
- [ ] **Step 2: Chạy** `go test ./internal/project -run 'EitherOrder|UserAPIConfig|ClientTS' -count=1`. Expected: FAIL.
- [ ] **Step 3: Cài đặt.**
  - `openapi-ts.config.mjs`: `input: '../openapi.yaml'`, output `src/api/generated` với `importFileExtension: '.js'`, `runtimeConfigPath` trỏ tới `src/api/config.ts`. Bỏ phần `render` viết lại đường dẫn cho file này.
  - `client-ts`: chỉ có khi tồn tại `web/openapi-ts.config.mjs`; phụ thuộc `api` và quy tắc cài npm; chạy `cd web && npx --no-install openapi-ts`. `@hey-api/openapi-ts` 0.99.0 là devDependency của cả ba framework.
- [ ] **Step 4: Sinh lại SDK Order.** `make example-order FRONTEND=react DIR=<mới>`, `make client-ts` trong project, chép `web/src/api/generated/` về overlay. Chạy lại với Vue và vanilla. Expected: ba framework cho SDK giống nhau từng byte.
- [ ] **Step 5: Cập nhật** `frontend-contract.yml` và `addSmokeGreeter` theo đường dẫn mới.
- [ ] **Step 6: Chạy** `go vet -tags boilerplate_e2e ./... && go test ./...`. Expected: PASS.
- [ ] **Step 7: Commit** `refactor!: generate the TypeScript SDK from web/`

---

### Task 7: ESLint trong ứng dụng

**Files:**
- Create: `scaffold/base/web/eslint.config.mjs`, `scaffold/frontend/vue/eslint.config.mjs`, `internal/project/frontend_lint_test.go`
- Delete: `scaffold/{base,examples/order}/web/.lint/`
- Modify: ba `package.json` và lock, `scaffold/embed.go`, `internal/project/scaffold.go`, hai Makefile, hai `.gitlab-ci.yml`, `frontend-contract.yml`, các file ignore

**Interfaces:**
- Consumes: bố cục `src/api/` (Task 6).
- Produces: script `lint` = `eslint . --max-warnings 0`; Make `lint-frontend`.

- [ ] **Step 1: Viết test hỏng** `TestFrontendLint` (cần npm, bỏ qua khi `-short`), cho ba framework trên project `none` có `rest`: `npm ci`, `npm run lint` đạt khi chưa sửa gì; sau đó ghi từng file dưới đây, chạy lint, đòi hỏi mã thoát khác 0 và output có tên luật, rồi xóa file.

| File | Nội dung | Luật |
|---|---|---|
| `src/a.ts` | `fetch("/v1/items/list")` | `no-restricted-globals` |
| `src/a.ts` | `new XMLHttpRequest()` | `no-restricted-globals` |
| `src/a.ts` | `new WebSocket("/v1/x")`, `new EventSource("/v1/x")` | `no-restricted-globals` |
| `src/a.ts` | `import axios from "axios"` | `no-restricted-imports` |
| `src/a.ts` | `import("axios")` | `no-restricted-syntax` |
| `src/a.ts` | `require("ky")` | `no-restricted-syntax` |
| `src/a.ts` | `/* eslint-disable */ fetch("/v1/x")` | `no-restricted-globals` |
| `src/pages/a.ts` | `import { client } from "../api/generated/client.gen.js"` | `no-restricted-imports` |
| `src/a.tsx` (React) | `window.fetch` trong `onClick` | `no-restricted-globals` |
| `src/A.vue` (Vue) | `globalThis.fetch` trong `<script setup lang="ts">` | `no-restricted-globals` |

  Các ca phải đạt: `src/api/a.ts` gọi `fetch` và import `./generated/client.gen.js`; `src/pages/a.ts` import `../api/a.js`.
  Thêm `TestVueESLintConfigMatchesBase`: bỏ import `vue-eslint-parser` và khối `**/*.vue` khỏi bản Vue bằng `cutHunks`, phần còn lại phải bằng bản base từng byte.
- [ ] **Step 2: Chạy** `go test ./internal/project -run 'FrontendLint|VueESLint' -count=1`. Expected: FAIL.
- [ ] **Step 3: Cài đặt.** Dựng từ `.lint/eslint.config.mjs` hiện có, giữ `noInlineConfig`. Bỏ qua `dist/` và `src/api/generated/`. Thông báo lỗi chỉ dẫn gọi API qua module trong `src/api/`, không nhắc Order. devDependencies: `eslint` 10.16.0, `@typescript-eslint/parser` 8.75.0; chỉ Vue có `vue-eslint-parser` 10.5.1.
- [ ] **Step 4: Chuyển nơi gọi lint.** `lint-frontend` chạy `npm --prefix web run lint`; GitLab `frontend-check` chạy lint, test, build; `frontend-contract.yml` lấy cache npm theo `web/package-lock.json`. Xóa `TestFrontendSkeletonLint` và quy tắc drift của `.lint`.
- [ ] **Step 5: Chạy** `go test ./...`, và `make lint-frontend` trong project Order của cả ba framework. Expected: PASS, không cảnh báo.
- [ ] **Step 6: Commit** `refactor!: lint the frontend from its own package`

---

### Task 8: Hướng dẫn trong Agent Harness Kit

**Files (dưới `scaffold/agent-harness/.claude/`; viết bằng tiếng Anh):**
- Modify: `agent-harness/instructions/project.md:19,50,53`; `agent-harness/references/{testing.md:37,add-a-resource.md:192,review-criteria.md:17,22,shadcn.md}`; `agents/{project-implementer.md:25,project-reviewer.md:29}`; `skills/{frontend-change,project-review,project-change,project-verify,write-spec,implement-plan,write-plan}`
- Test: `internal/project/harness_test.go`

**Interfaces:**
- Consumes: `web/`, `web/src/api`, `make lint-frontend|test-frontend|frontend|client-ts`, service `frontend`.

- [ ] **Step 1: Viết test hỏng** `TestHarnessUsesOneFrontendLayout`: không file nào của kit chứa `web/frontend`, `web/.lint`, `clients/typescript`, `web/orders.ts`, `list-page`, `web/order-view`; `frontend-change` có `web/src/api`, `make lint-frontend` và `make client-ts`. `harnessWordLimits` giữ nguyên.
- [ ] **Step 2: Chạy** `go test ./internal/project -run Harness -count=1`. Expected: FAIL, liệt kê các file còn đường dẫn cũ.
- [ ] **Step 3: Viết lại.** Agent biết framework từ danh sách component mà hook SessionStart in ra. Mỗi project có một ứng dụng, nên bỏ hướng dẫn chọn ứng dụng. Nêu rõ `web/src/api/` là nơi duy nhất gọi HTTP và dùng SDK. Chạy `make harness-examples` nếu nguồn trong `scripts/harness_examples.go` đã đổi.
- [ ] **Step 4: Chạy thử `shadcn.md`** trong project tạm React và Vue (shadcn 4.24.1, shadcn-vue 2.9.0, Tailwind 4.3.5): alias `@/*` đặt thẳng trong `web/tsconfig.json`; sửa `vite.config.ts` có sẵn ở cả hai framework, giữ proxy và cấu hình Vitest; thêm một component `button` và dùng nó trong trang. Expected: `make lint-frontend test-frontend frontend` và `docker compose build frontend` đạt. Tài liệu ghi đúng các lệnh đã chạy.
- [ ] **Step 5: Chạy** `go test ./...` và `go run ./scripts harness_examples --check`. Expected: PASS.
- [ ] **Step 6: Commit** `docs(harness): follow the single frontend layout`

---

### Task 9: CI và tài liệu của repo

**Files:**
- Modify: `.github/workflows/go.yml`, `README.md`, `docs/cli.md`, `AGENTS.md` (`CLAUDE.md` là symlink tới file này), `scaffold/base/README.md`, `scaffold/examples/order/README.md`, `README.md.tmpl`
- Test: `internal/project/skeleton_docs_test.go`

- [ ] **Step 1: CI.** Trong `go.yml`, phần Go của skeleton và Order chạy một lần với React. Thêm job `frontend`, ma trận `[react, vue, vanilla]`: tạo project Order bằng `make example-order FRONTEND=${{ matrix.frontend }}`, chạy `make lint-frontend test-frontend frontend`, rồi `make client-ts` và đòi hỏi `openapi.yaml` cùng `web/src/api/generated` không đổi. Job này cài Buf như job `example-order`. Cache npm theo `scaffold/frontend/${{ matrix.frontend }}/package-lock.json`. Skeleton của ba framework đã có `go test ./...` trong job Build kiểm tra.
- [ ] **Step 2: Test tài liệu.** Thêm `TestDocsUseCurrentFrontendLayout`: các file ở mục Files (trừ `go.yml`) không chứa `web/frontend`, `web/.lint`, `clients/typescript`, `FRONTEND_ORDER_API`, `FRONTEND_TODO_API`. Với `README.md`, bỏ qua mục "Dormant demo entry points". Chạy, expected: FAIL.
- [ ] **Step 3: Viết lại tài liệu.** `README.md` và `docs/cli.md` nêu: một frontend cho mỗi project; muốn đổi framework thì tạo project mới; harness luôn được cài; project do CLI cũ tạo không được hỗ trợ; menu hai bước. `AGENTS.md`: bố cục repo có `scaffold/frontend/`, thứ tự bốn lớp, cách sửa nguồn frontend, tham số `FRONTEND`, và bỏ "all three SPAs".
- [ ] **Step 4: Chạy** `go test ./...`, và `go run github.com/rhysd/actionlint/cmd/actionlint@latest .github/workflows/go.yml` nếu máy tải được. Expected: PASS; nếu bỏ qua actionlint thì ghi rõ trong báo cáo.
- [ ] **Step 5: Commit** `docs: describe the single frontend layout` và `ci: check each frontend framework`

---

### Task 10: Kiểm chứng toàn bộ

**Files:** chỉ sửa khi bước dưới lộ lỗi; mỗi lỗi có test tái hiện và commit `fix:` riêng.

- [ ] **Step 1:** `go vet ./... && go vet -tags boilerplate_e2e ./... && go test -count=1 ./...`. Expected: PASS.
- [ ] **Step 2:** `make skeleton-generated`. Expected: `git status --short` rỗng.
- [ ] **Step 3:** `make smoke-boilerplate` (cần Docker). Expected: PASS với React và Vue.
- [ ] **Step 4: Chạy thật.** Tạo project Order có React, bật các phụ thuộc và `rest` bằng Compose, chạy `npm run dev` trong `web/`. Mở `http://localhost:5173`, tạo một đơn hàng qua giao diện. Expected: đơn xuất hiện trong danh sách, request `/v1/...` đi qua cổng 5173, console không có lỗi. Dọn đúng các container và tiến trình đã bật.
- [ ] **Step 5: Báo cáo** kết quả từng bước, kể cả bước không chạy được và lý do.
