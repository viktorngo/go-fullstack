# Dự án sinh ra không có Todo mặc định

Ngày: 19/12/2026. Trạng thái: chờ duyệt.

## Mục đích và lý do

Người dùng của `go-fullstack new` sẽ dùng AI để viết code. Họ không cần code
mẫu Todo, nhưng cần cấu trúc và best practice của stack được bảo vệ để AI của
họ không viết sai. Hiện nay Todo vừa là code mẫu vừa là nội dung thật của các
component `rest`, `grpc`, `consumer`, `worker` và ba bản SPA. Bỏ Todo thô bạo sẽ
làm mất ví dụ chạy được và làm hàng rào kiểu "chỉ có chữ" yếu đi.

Thiết kế này đổi bản mặc định thành một khung rỗng có hàng rào bằng máy, đưa mẫu
vào harness cho AI tham khảo, và giữ Todo như một lựa chọn qua cờ `--example`.

## Mục tiêu

1. `go-fullstack new` mặc định sinh dự án không có Todo, vẫn biên dịch và qua
   `go test ./...`.
2. Dự án sinh ra có test kiến trúc bắt được vi phạm layering và vài quy ước
   quan trọng mà AI dễ sai.
3. Harness (Claude Code và Codex) có mẫu đầy đủ về cách thêm một resource, luôn
   đúng với code Todo thật của repo template.
4. Cờ `--example todo` sinh lại đúng bản đầy đủ như hiện nay.
5. Bộ eval và smoke test hiện có của repo template tiếp tục chạy.

## Không phải mục tiêu

- Không xóa Todo khỏi repo template. Todo vẫn là fixture và nguồn của mẫu.
- Không thiết kế lại layering. `CLAUDE.md` giữ nguyên là nguồn luật.
- Không kiểm tra bằng AST các quy ước ngữ nghĩa (idempotent consumer, outbox,
  `kafka.Permanent`, workflow id từ business key). Phần này do reviewer agent và
  mẫu lo.
- Không viết lại bộ `evals/`.

## Điều không được xảy ra

- Test kiến trúc pass trống rỗng và bị tin là đã bảo vệ khi chưa có code.
- Mẫu trong harness lệch khỏi code Todo thật mà không ai biết.
- Harness trỏ tới file không tồn tại trong dự án sinh ra, ví dụ
  `internal/biz/todo.go`.
- Bản mặc định còn sót tham chiếu Todo trong README, config, compose, CI hay
  biến môi trường.

## Ràng buộc

- Module và CLI hiện có phải tương thích. Cờ mới là bổ sung, không đổi cờ cũ.
- Sinh dự án đi qua `sourcePaths()` trong `scaffold.go` và bảng `catalog`.
- Không đưa secret vào file sinh ra.
- Quy ước commit theo Conventional Commits; file sinh ra nằm cùng commit với nguồn.

## Các hướng đã cân nhắc

- **A. Khung rỗng và hàng rào bằng máy.** AI bị chặn khi vi phạm import nhưng
  không có mẫu nên dễ sai phong cách. Test pass trống rỗng khi chưa có code.
- **B. Giữ một resource mẫu tối thiểu.** AI bắt chước tốt nhưng dễ copy chi tiết
  riêng của mẫu, và người dùng phải dọn mẫu.
- **C. Khung rỗng, mẫu nằm trong harness.** Mẫu không nối vào runtime, repo
  template vẫn giữ Todo làm fixture nên không phải viết lại eval.

**Đã chọn: C kết hợp hàng rào bằng máy của A.** Lý do: AI vừa có mẫu đúng để tham
khảo, vừa bị test chặn khi vi phạm, và eval cùng smoke test cũ không bị ảnh
hưởng.

## Thiết kế

### 1. Dự án sinh ra mặc định (không có `--example`)

- Giữ khung: `internal/biz`, `internal/data`, `internal/service` với
  `ProviderSet` rỗng; `cmd/server` và Wire; `internal/server` (health, HTTP,
  gRPC); `internal/conf`; Dockerfile, Makefile, CI, README.
- `sourcePaths()` không còn nối danh sách `todo` và `todoMigrationFiles` khi chọn
  `rest`, `grpc`, `consumer`, `worker`. Các file Todo bị bỏ khỏi `catalog` của
  `consumer` và `worker`.
- `consumer` và `worker` còn phần hạ tầng chung: `internal/transport/kafka`,
  `internal/transport/temporal`, `internal/server/kafka.go`,
  `internal/server/temporal.go`, ở dạng chưa đăng ký handler hay workflow nào.
  Chúng chạy được nhưng chưa làm gì. Đây là điều đã chấp nhận.
- Ba component SPA (`frontend`, `frontend-react`, `frontend-vue`) mặc định hiển
  thị một trang giới thiệu Go-fullstack, không gọi API Todo. Các file riêng của
  Todo (`web/todos.ts`, `web/list-page.ts`, `web/todo.css`, client TypeScript
  sinh từ proto, lint phân trang) chỉ được cấp khi có `--example todo`.

### 2. Cờ `--example todo`

- Sinh ra đúng bản đầy đủ như hiện nay: danh sách `todo`, migration, config
  Todo, SPA Todo, README Todo.
- Cờ chỉ nhận giá trị `todo`. Giá trị lạ trả lỗi rõ ràng.

### 3. Hàng rào bằng máy trong dự án sinh ra

- Hai lớp bổ sung cho nhau:
  - **`go-arch-lint`** ([fe3dback/go-arch-lint](https://github.com/fe3dback/go-arch-lint))
    lo đồ thị import giữa `biz`, `data`, `service`, `server`, `cmd` và luật vendor
    (ví dụ `biz` không import `ent`; `database/sql` là thư viện chuẩn nên tool luôn cho phép, luật này do `archtest` giữ). Luật nằm trong
    `.go-arch-lint.yml` ở gốc dự án sinh ra. Tool được chạy bằng
    `go run github.com/fe3dback/go-arch-lint@v1.19.3 check` (không dùng `tool`
    directive vì spike cho thấy nó kéo 41 dòng indirect vào `go.mod`). Các file sinh ra
    (`ent`, `*.pb.go`, `wire_gen.go`) bị loại khỏi phạm vi quét. Chạy trong CI
    (job `arch-lint`) và bằng `make lint-arch`. **Đã chọn (Task 6):** không gắn
    `go-arch-lint` vào hook, vì `go run github.com/fe3dback/go-arch-lint@v1.19.3`
    cần mạng để tải module ở lần chạy đầu, và hook không nên phụ thuộc vào mạng. Snapshot của staged tree không phải là trở ngại: `commit-gate.sh` lấy ra
    toàn bộ staged tree nên tool vẫn quét được. Hook vẫn chạy `go test -count=1 ./...` và
    `go vet ./...` trên snapshot cho mỗi module có file Go được stage (trừ khi dự
    án cấu hình `project-check` riêng), nên `archtest` chạy theo trong hook;
    `go-arch-lint` chỉ chạy trong CI và `make lint-arch`.
  - **`internal/archtest/`** (thu nhỏ từ
    `evals/project-implementer/boundaries_test.go`) chỉ giữ những gì
    `go-arch-lint` không biểu diễn được, chạy bởi `go test ./...`. Cụ thể là luật
    "`biz` chỉ import `api` để lấy enum lý do lỗi", vì tool chỉ thấy package
    `api/<domain>/<version>` chứ không thấy ký hiệu được dùng.
- Thêm các kiểm tra AST vào `archtest`:
  - Hàm `New*Repo` trong `data` phải trả kiểu interface khai báo ở `biz`.
  - Không dùng `context.Background()` hoặc `context.TODO()` trong `service`,
    `biz`, `data` (trừ file test). Ngoại lệ duy nhất (Task 6,
    `TestNoBackgroundContext`): hàm `New*` ở cấp package không nhận tham số
    `context.Context`, vì Wire gọi các constructor này lúc khởi động và không có
    `ctx` của request để truyền xuống (ví dụ `NewData` của Todo dùng
    `context.Background()` cho auto migration). Ngoại lệ xét theo tên hàm.
  - Hàm exported trong `data` không trả kiểu của ent.
  - Mỗi lớp có `ProviderSet`.
- Test phải báo rõ khi chạy trên khung rỗng (ví dụ log số file đã quét) để không
  bị hiểu là đã bảo vệ khi chưa quét gì.

### 4. Mẫu trong harness

- Thêm `references/examples/todo/` vào cả harness Claude Code và Codex, gồm proto,
  `biz`, `data`, `service`, test, publisher, workflow. File Go đặt đuôi
  `.go.txt` để không bị biên dịch trong dự án sinh ra.
- Thêm `references/add-a-resource.md`, bám checklist trong `CLAUDE.md` và trỏ tới
  từng file mẫu.
- Mẫu được sinh từ code Todo thật bằng `make harness-examples`. CI của repo
  template chạy lệnh đó rồi so sánh để bắt lệch, và sinh một dự án thử để biên
  dịch mẫu.
- Các hướng dẫn trong harness chỉ trỏ tới đường dẫn tồn tại trong dự án sinh ra.

### 5. Test và tài liệu của repo template

- `smoke_test.go` và `smoke_frontend_test.go`: thêm ca "sinh dự án mặc định, build
  và test". Ca Todo hiện có chuyển sang dùng `--example todo`.
- `scaffold/README.md`, `scaffold/configs/todo.yaml`, `compose.yaml`,
  `.gitlab-ci.yml`, các biến `TODO_*`: bản mặc định không còn nhắc Todo.
- `README.md` và `docs/cli.md` ghi cờ mới.

## Các quyết định của tôi sau khi kiểm tra với góc nhìn builder

Đây là các lựa chọn tôi tự đưa ra, chưa được bạn xác nhận. Hãy sửa nếu không đồng ý.

1. **Cách tạo file Go không có Todo.** Các file như `internal/server/http.go`,
   `grpc.go`, `kafka.go`, `temporal.go`, `oauth2.go`, `cmd/server/apps.go` và
   `wire_gen.go` hiện chứa Todo. Chỉ bỏ file khỏi `sourcePaths()` là không đủ. Tôi
   chọn **biến thể khung nằm trong `scaffold/`, thay thế lúc sinh**, theo đúng tiền
   lệ của `scaffold/oauth2-disabled.go.tmpl`. Repo template không bị refactor, nên
   Todo vẫn là fixture. Mỗi biến thể có `wire_gen.go` commit sẵn. CI kiểm tra
   biến thể này biên dịch được trong dự án thử.
2. **Lưu trữ trong khung.** Khung giữ `*Data` với các client dùng chung (DB, Kafka,
   Temporal) theo config, cùng cấu hình ent và Atlas nhưng không có schema và
   không có migration. Lý do: AI của người dùng sẽ thêm resource ở lớp `data`, và
   khung cần sẵn đường đi đúng. Nếu ent không chạy được với schema rỗng, builder
   báo lại để chọn phương án khác.
3. **`api/` rỗng.** Khung có `api/` rỗng. `make api` phải chạy được khi chưa có
   proto. `rest` chạy với health và Swagger rỗng. Client TypeScript sinh ra, lint
   phân trang và `frontend-contract.yml` chỉ có khi dùng `--example todo`.
4. **`archtest` không pass trống rỗng.** Trên khung rỗng, quét 0 file là hợp lệ và
   test ghi log. Việc chứng minh test bắt được lỗi do một **self-test dùng fixture
   sai** trong `testdata` đảm nhận, chạy trong repo template. Kiểm tra
   `ProviderSet` dùng AST và đối chiếu với `internal/data/providers.go`.
5. **`make harness-examples`.** Danh sách file nguồn liệt kê tường minh. Script đổi
   đuôi `.go` thành `.go.txt` và thay module path bằng một placeholder. CI sinh dự
   án `--example todo`, so sánh với thư mục mẫu sau khi đảo đổi tên, và dự án đó
   tự biên dịch. Quy tắc "không còn chuỗi `todo`" chỉ ngoại lệ cho
   `references/examples/` và `add-a-resource.md`.
6. **`--example todo` với tập component.** Cờ được phép dùng khi có ít nhất một
   component dùng Todo (`rest`, `grpc`, `consumer`, `worker`, hoặc SPA). Chỉ chọn
   SPA vẫn hợp lệ như hành vi hiện nay (backend lấy qua `FRONTEND_TODO_API`).
   Quy tắc "không còn `todo`" của bản mặc định bao gồm cả `web/*/src` và tên gói
   trong `package.json`, `package-lock.json`.
7. **Tương thích dự án cũ.** Người chạy lại `new` với cùng tham số sẽ nhận bản khung
   mặc định, đây là hệ quả của quyết định đổi mặc định. `project update` không
   bao giờ xóa file Todo của dự án cũ; nó nhận ra dự án có Todo qua sự hiện diện
   của file và giữ nguyên. Builder đối chiếu với `project_update_test.go`.

## Bước thử nhanh trước khi lập kế hoạch

Làm đầu tiên, trước mọi thay đổi khác, vì kết quả có thể đổi thiết kế mục 3. Thử
trên một dự án khung rỗng tạm (không commit) và ghi lại kết quả vào doc:

1. `go-arch-lint check` có chạy được khi một component khai báo trong
   `.go-arch-lint.yml` chưa có file Go nào không, hay báo lỗi.
2. Loại file sinh ra bằng cấu hình (`excludeFiles` hoặc tương đương) có hoạt động
   với `ent`, `*.pb.go`, `wire_gen.go` không.
3. Tool có báo được file hoặc thư mục không thuộc component nào không. Nếu có,
   dùng để giữ cấu trúc thư mục. Nếu không, `archtest` thêm kiểm tra thư mục.
4. Khai báo qua `tool` directive trong `go.mod` có chạy đúng với Go 1.27 và
   không kéo thêm phụ thuộc đáng kể vào `go.mod` của người dùng không.
5. Cố tình thêm một import sai lớp và một import `database/sql` vào `biz`: tool
   phải fail.

Nếu bước 1 hoặc 2 thất bại không khắc phục được, quay lại phương án dùng toàn bộ
AST trong `archtest` như trước và cập nhật lại mục này.

### Kết quả thử nghiệm (đã chạy ngày 19/12/2026)

Môi trường: dự án khung tạm ngoài repo (module `example.com/proj`, `go 1.27.0`,
mỗi package `internal/{biz,data,service,server,conf}` một `doc.go`, thêm
`internal/data/ent`, `api/todo/v1`, `cmd/server`). Máy có Go mặc định 1.26.4,
`go.mod` yêu cầu 1.27.0 nên toolchain tự tải về; mọi lệnh bên dưới chạy với
`go1.27.0 darwin/arm64`. Phiên bản chốt: **`go-arch-lint v1.19.3`** (bản mới nhất
tại thời điểm thử, hỗ trợ arch file version 1..3). Mọi lệnh chạy ở gốc dự án.

**Tóm tắt:** điểm 1, 2, 3, 4 đạt. Điểm 5 đạt một phần: sai lớp và `ent` trong
`biz` bị bắt, nhưng `database/sql` thì không (xem điểm 5). Cấu hình ở cuối mục
này chạy được và dùng lại cho Task 6. Mục 3 của thiết kế cần chỉnh nhỏ, không
phải đổi phương án.

**1. Component rỗng.** Lệnh: `go tool go-arch-lint check`.
- Thư mục component tồn tại nhưng chưa có file `.go`: `OK - No warnings found`, exit 0.
- Thư mục component chỉ có file bị loại (`a.pb.go`): exit 0.
- Thư mục component không tồn tại: exit 1, `not found directories for 'internal/empty/**' in '.../internal/empty/**'`.
- Kết luận: đạt. Khung phải luôn tạo sẵn thư mục của mọi component khai báo
  (mỗi thư mục có `doc.go`), và `.go-arch-lint.yml` chỉ khai báo component mà
  thư mục có mặt trong biến thể khung (ví dụ bản không `ent` thì bỏ component `ent`).

**2. Loại file sinh ra.** Đặt import sai lớp vào `api/todo/v1/todo.pb.go`,
`internal/server/wire_gen.go`, `internal/data/ent/client.go` rồi chạy `check`.
- Có `excludeFiles` như config bên dưới: `OK`, exit 0.
- Bỏ regex `.pb.go`: exit 1, `Component api shouldn't depend on example.com/proj/internal/data in .../api/todo/v1/todo.pb.go:4`.
- Cùng vi phạm trong file viết tay (`internal/server/hand.go`): exit 1, tức loại trừ không làm tool mù.
- Lưu ý: `excludeFiles` là regex khớp với đường dẫn tuyệt đối. Regex neo
  `^internal/data/ent/.*$` **không khớp** (hai file ent bị báo "not attached");
  phải viết `^.*/internal/data/ent/.*$`. Component `ent` vẫn khai báo để `data`
  được phép import `internal/data/ent`; file trong đó bị loại nên không bị quét.
- Kết luận: đạt với `ent`, `*.pb.go`, `*_grpc.pb.go`, `*_http.pb.go`, `wire_gen.go`.

**3. File không thuộc component.** Tạo `internal/stray/a.go`, `pkg/b.go`, `tools.go`.
- Đầu ra: `File /internal/stray/a.go not attached to any component in archfile`
  (tương tự cho `/pkg/b.go`, `/tools.go`), `total notices: 3`, exit 1.
- Thư mục stray chỉ có `README.md` (không có `.go`): không báo, exit 0.
- Kết luận: đạt cho **file `.go`**; không bắt được thư mục không có file Go. Vì
  vậy file `.go` đặt ở gốc module, như `tools.go`, bị báo; nếu dự án cần file như
  vậy thì khai báo thêm component hoặc loại qua `excludeFiles`. `archtest` chỉ cần
  kiểm tra thư mục nếu muốn cấm thư mục không có Go.

**4. `tool` directive.** Lệnh: `go get -tool github.com/fe3dback/go-arch-lint@v1.19.3`,
rồi `go mod tidy`, `go build ./...`, `go tool go-arch-lint check`, `go tool go-arch-lint version`.
- `go.mod` có dòng `tool github.com/fe3dback/go-arch-lint`; `go tool go-arch-lint version`
  in `v1.19.3`; `check` chạy 1,4 giây sau khi đã biên dịch.
- Kết luận: chạy đúng với Go 1.27.0. Chi phí: sau `go mod tidy`, `go.mod` có
  **41 dòng `// indirect`** (nguồn: `d2`, `gonum/plot`, `goja`, `chroma`,
  `x/net`, `x/crypto`...) và `go.sum` 266 dòng. Phần này **đáng kể**, và MVS có
  thể nâng phiên bản các module dùng chung (ví dụ `golang.org/x/net v0.61.0`,
  `x/sys`, `x/text`) trong dự án người dùng. Đây là điều Task 6 phải chấp nhận hoặc
  tránh bằng cách cài riêng (`go run github.com/fe3dback/go-arch-lint@v1.19.3` trong
  CI, không vào `go.mod`). Chưa thử trên `go.mod` thật của repo template, nên chưa
  biết có module nào bị nâng.

**5. Import sai.**
- `service` import `internal/data`: exit 1, `Component service shouldn't depend on example.com/proj/internal/data in ./internal/service/bad.go:3`.
- `biz` import `internal/data`: exit 1, báo tương tự.
- `biz` import `internal/data/ent`: exit 1, báo tương tự.
- `biz` import `entgo.io/ent`: exit 1, `Component biz shouldn't depend on entgo.io/ent`.
- `biz` import `api/todo/v1` (cho phép): exit 0.
- `biz` import `database/sql`: **exit 0, không báo**. Nguyên nhân (đọc mã
  nguồn `internal/services/checker/checker_imports.go`): với import thuộc thư
  viện chuẩn, `checkImport` luôn trả `true`; khai báo `vendors: sql: {in: database/sql}`
  không có tác dụng.
- Test file (`*_test.go`) bị loại, nên import sai trong test không bị bắt.
- Kết luận: đạt cho đồ thị import và vendor bên thứ ba; **thất bại với thư viện
  chuẩn**, không khắc phục được bằng cấu hình.

**Hệ quả cho mục 3 (đề xuất, chưa sửa mục 3).** Điểm 1 và 2 đạt nên giữ phương án
hai lớp. Chỉ cần chỉnh hai chỗ: (a) luật "`biz` không import `database/sql`" phải
chuyển sang `archtest` (AST, đọc import), không thuộc `go-arch-lint`; phần vendor
của `go-arch-lint` chỉ còn lo `entgo.io/ent`, driver Postgres, `kafka`, `temporal`;
(b) quyết định có để `go-arch-lint` vào `tool` directive (kéo 41 indirect) hay chạy
bằng `go run ...@v1.19.3` trong CI, theo Task 6.

**Cấu hình đã chạy được (dùng lại ở Task 6):**

```yaml
version: 3
workdir: .
allow:
  depOnAnyVendor: false
  deepScan: true

excludeFiles:
  - '^.*\.pb\.go$'
  - '^.*_grpc\.pb\.go$'
  - '^.*_http\.pb\.go$'
  - '^.*wire_gen\.go$'
  - '^.*_test\.go$'
  - '^.*/internal/data/ent/.*$'

components:
  api:     { in: api/** }
  biz:     { in: internal/biz/** }
  data:    { in: internal/data }
  ent:     { in: internal/data/ent/** }
  service: { in: internal/service/** }
  server:  { in: internal/server/** }
  conf:    { in: internal/conf/** }
  cmd:     { in: cmd/** }

commonComponents: [conf]

vendors:
  ent: { in: entgo.io/ent/** }

deps:
  biz:
    mayDependOn: [api]
  data:
    mayDependOn: [biz, ent]
    canUse: [ent]
  service:
    mayDependOn: [biz, api]
  server:
    mayDependOn: [service, biz, api]
  cmd:
    anyProjectDeps: true
    anyVendorDeps: true
```

Giới hạn chưa thử: luật `internal/transport/*`, `internal/observability`, vendor
`franz-go`/`temporal`, và `go.mod` thật của repo template. Cấu hình trên cũng
chưa kiểm tra luật "`biz` chỉ import `api` để lấy enum lỗi" (đã dự kiến cho `archtest`).

## Để builder quyết

- Tên và vị trí cụ thể của các job CI, tên biến môi trường thay cho `TODO_*`.
- Nội dung trang giới thiệu Go-fullstack và cách mỗi SPA dựng nó.
- Cách `project update` (`project_update.go`) xử lý dự án được sinh có hoặc không
  có `--example`.
- Có giữ proxy API trong `internal/server/spa.go` ở bản mặc định hay không.
- Cách đồng bộ giữa hai harness (Claude Code và Codex) cho thư mục mẫu.

## Cách kiểm chứng

- Dự án mặc định: `go build ./...`, `go test ./...` qua; không còn chuỗi `todo`
  (không phân biệt hoa thường) trong file sinh ra, trừ khi nằm trong
  `references/examples/`.
- Dự án có `--example todo`: smoke test hiện có qua.
- Cố tình thêm một import sai lớp vào dự án mặc định: `go-arch-lint` phải fail.
  Thêm một `New*Repo` trả struct cụ thể: `archtest` phải fail.
- Sửa code Todo thật mà không chạy `make harness-examples`: CI phải fail.
