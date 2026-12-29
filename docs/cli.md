# Hướng dẫn sử dụng CLI của go-fullstack

`go-fullstack` tạo project Go/Kratos từ các component bạn chọn. Bạn có thể bắt đầu với một API và thêm gRPC, frontend, Kafka hoặc Temporal khi cần. Mỗi project nhận module Go riêng và cấu hình chạy. Mặc định project là một khung rỗng, chưa có resource nghiệp vụ nào. Thêm `--example order` nếu muốn có ví dụ Order (đơn hàng, tồn kho, outbox, consumer Kafka và workflow Temporal) làm mã mẫu.

## 1. Cài CLI

Cài CLI từ GitHub với Go **1.27 trở lên**. Binary chứa sẵn template nên bạn có thể tạo project mà không cần clone repo.

```sh
go install github.com/viktorngo/go-fullstack@latest
go-fullstack --help
```

Nếu shell chưa tìm thấy `go-fullstack`, thêm thư mục mà `go env GOBIN` in ra vào `PATH`. Khi `GOBIN` trống, dùng `$(go env GOPATH)/bin`.

- Để tạo project, cần Make và Buf trên `PATH`. Nếu chưa có Buf, cài phiên bản dùng trong CI bằng `go install github.com/bufbuild/buf/cmd/buf@v1.76.0`. Lần sinh mã đầu tiên, Go tải các plugin protobuf theo phiên bản đã ghim.
- Để chạy stack phát triển bằng container, dùng Docker với Docker Compose **v2.20.0 trở lên**.
- Nếu build frontend trực tiếp trên máy, cần Node.js **22.18 trở lên** và npm. Docker tự cung cấp Node.js khi build frontend trong container.

Để build CLI từ mã nguồn đã clone, chạy `make cli` trong repo rồi dùng `./bin/go-fullstack`.

Mã Go của CLI nằm ở `main.go` (gốc repo) và `internal/`: `internal/cli` phân tích lệnh, `internal/project` sinh và cập nhật project. Khung rỗng mà CLI sinh ra khi không có `--example` nằm trong `scaffold/base/`; file Go ở đó mang đuôi `.go.tmpl` nên chỉ được build và test trong project sinh ra. Sau khi sửa khung, chạy `make test-skeleton` để sinh một project `none` đủ component rồi chạy `go vet ./...` và `go test ./...` trong đó. Nếu thay đổi ảnh hưởng tới mã sinh tự động (`conf.proto`, injector hoặc provider set của Wire), chạy `make skeleton-generated` để sinh lại `conf.pb.go.tmpl` và `wire_gen.go.tmpl`. Mã SPA trong `web/` của project được ghép từ bốn thư mục, thư mục sau ghi đè thư mục trước: `scaffold/base/web` (chung mọi framework), `scaffold/frontend/<react|vue|vanilla>`, `scaffold/examples/order/web` (mã Order chung) và `scaffold/examples/order/frontend/<react|vue|vanilla>` (trang Order của từng framework). Mã mẫu Order nằm riêng trong `scaffold/examples/order/` và chỉ được áp lên khi chạy với `--example order`. Nếu muốn sửa mẫu Order, chạy `make example-order` để sinh một project Order đầy đủ (mặc định dùng React; thêm `FRONTEND=vue` hoặc `FRONTEND=vanilla` để đổi framework). Sửa và kiểm thử trong project đó. Chỉ chép về `scaffold/examples/order/` những file đã có sẵn trong overlay hoặc file mới chỉ dành cho Order, đặt đúng logical path; riêng file Go cần thêm đuôi `.tmpl`. Thay đổi ở file dùng chung thì sửa thẳng trong `scaffold/base/`, không chép vào overlay. Xem [Work on the template](../README.md#work-on-the-template).

## 2. Tạo và chạy project đầu tiên

Chạy từ thư mục cha nơi bạn muốn đặt project. Thay `example.com/my-service` bằng module Go của bạn. Thư mục `my-service` sẽ được CLI tạo.

```sh
go-fullstack new my-service --module example.com/my-service
```

Menu có hai bước:

1. Chọn component: dùng ↑/↓ để di chuyển, Space để đánh dấu và Enter để xác nhận.
2. Chọn frontend: dùng ↑/↓ để di chuyển và Enter để chọn `frontend-react`, `frontend-vue`, `frontend-vanilla` hoặc `none`. Mục `none` chỉ xuất hiện khi bước 1 đã chọn ít nhất một component.

Mỗi project có tối đa một frontend. Muốn đổi framework thì tạo project mới. Agent Harness Kit luôn được cài nên không có trong menu. Chọn ít nhất một component chạy được. Sau đó, dùng Docker Compose để chạy các component đã chọn.

### Chọn khung rỗng hay mẫu Order

Khi không có `--example`, CLI sinh khung rỗng: `api/` chưa có proto, `ProviderSet` của `biz`, `data` và `service` còn rỗng, REST chỉ phục vụ health probe và một tài liệu OpenAPI rỗng, `consumer` và `worker` chưa đăng ký handler hay workflow nào, còn frontend hiển thị trang giới thiệu tĩnh. README của project giải thích layering contract và các bước thêm resource đầu tiên. `make lint-arch` và `internal/archtest` kiểm tra luật import giữa các lớp. Mã Order cũng nằm trong `.claude/agent-harness/references/examples/order/` của Agent Harness Kit để agent tham khảo và không được biên dịch, còn `.claude/agent-harness/references/pattern-map.md` chỉ ra file mẫu cần chép cho từng loại yêu cầu.

Thêm `--example order` để sinh bản đầy đủ có ví dụ Order: proto cho đơn hàng và tồn kho, schema Ent và migration, outbox, consumer Kafka, workflow Temporal `OrderFulfillment`, cronjob hủy các đơn `PENDING` quá hạn và SPA Order của frontend đã chọn.

```sh
go-fullstack new order-demo --module example.com/order-demo --components rest,frontend-react --example order
```

Cờ chỉ nhận giá trị `order` và cần ít nhất một trong các component `rest`, `grpc`, `consumer`, `worker` hoặc một frontend. CLI ghi lựa chọn vào khóa `example` của `.boilerplate.json`, và `go-fullstack add` về sau làm theo khóa này. Khóa `example` là bắt buộc: `.boilerplate.json` thiếu khóa này, hoặc ghi giá trị đã bị bỏ như `todo`, bị từ chối và CLI liệt kê các giá trị hợp lệ (`none`, `order`).

`.boilerplate.json` ghi `"version": 3`. Project do CLI cũ tạo (version 1 hoặc 2) không được hỗ trợ: `list`, `add` và `update` từ chối và hướng dẫn dùng go-fullstack v0.2.0 cho project đó.

Tên biến môi trường của Compose bắt đầu bằng một tiền tố. Với khung rỗng, tiền tố là phần cuối của module viết hoa, ký tự không hợp lệ đổi thành `_`, ví dụ `MY_SERVICE` cho `example.com/my-service`. Với `--example order`, tiền tố là `ORDER`. Các ví dụ dưới đây viết `<PREFIX>`.

```sh
cd my-service
go-fullstack list
docker compose up --build -d
docker compose ps
```

Xem `README.md` trong project để biết URL và cấu hình của các component đã chọn. Nếu đã chọn `rest`, thêm `<PREFIX>_SWAGGER_ENABLED=true` trước lệnh `docker compose up` để bật Swagger UI. Với project `--example order`, dùng **Try it out** và **Execute** để gọi `GET /v1/orders/list`. Khung rỗng chỉ có tài liệu OpenAPI rỗng cho tới khi bạn thêm proto đầu tiên. [Swagger UI](http://127.0.0.1:8000/api/docs)

Swagger mặc định tắt. Khi chạy production, không đặt `KRATOS_SWAGGER_ENABLED`, hoặc đặt biến này thành `false`. Với Compose, biến tương ứng là `<PREFIX>_SWAGGER_ENABLED`.

File trong `configs/` khai báo các giá trị thay đổi theo môi trường ở dạng `${TÊN:mặc định}`, và biến môi trường `KRATOS_TÊN` ghi đè giá trị mặc định. README của project liệt kê tất cả các biến mà project đọc. [Bảng biến môi trường](../scaffold/base/README.md#environment-variables)

Xem log hoặc dừng stack bằng các lệnh sau.

```sh
docker compose logs -f
# Dừng xem log bằng Ctrl+C, rồi dừng stack khi xong.
docker compose down
```

CLI gợi ý `example.com/my-service` khi bạn bỏ qua `--module`. Với script hoặc CI, truyền cả `--module` và `--components` sau tên thư mục để bỏ qua các câu hỏi tương tác. CLI không hỏi về `--example`; bỏ cờ này nghĩa là dùng khung rỗng.

`go-fullstack new` tạo sẵn `.gitlab-ci.yml` ở thư mục gốc. Commit file này cùng project và push lên GitLab có runner hỗ trợ chạy container. Pipeline build và test Go khi push hoặc mở merge request. Nếu có frontend, pipeline chạy lint, test và build SPA đã cài. Nếu có `rest`, `grpc`, `consumer` hoặc `worker`, pipeline áp dụng migration lên một MySQL tạm; project Order còn so migration với schema Ent và chạy test outbox. Các job tùy chọn tự nhận component được thêm sau bằng `go-fullstack add`. [Hướng dẫn GitLab CI trong README mẫu](../scaffold/base/README.md#gitlab-ci)

## 3. Chọn component

Chọn ít nhất một component chạy được. Có thể chọn nhiều mode trong cùng một project, nhưng chỉ một trong ba frontend.

| Component | Mục đích | Phụ thuộc khi chạy |
| --- | --- | --- |
| `rest` | API HTTP với hợp đồng OpenAPI | MySQL |
| `grpc` | API gRPC với hợp đồng protobuf | MySQL |
| `oauth2` | Xác thực JWT qua JWKS và kiểm tra scope cho API | `rest` hoặc `grpc` và một IdP khi bật xác thực |
| `consumer` | Đọc Kafka và chuyển sự kiện từ outbox | MySQL và Kafka |
| `worker` | Chạy workflow và activity của Temporal | MySQL và Temporal |
| `cronjob` | Chạy tác vụ một lần rồi thoát | Lịch chạy bên ngoài nếu cần chạy định kỳ |
| `frontend-react` | SPA dùng React | REST backend |
| `frontend-vue` | SPA dùng Vue | REST backend |
| `frontend-vanilla` | SPA dùng TypeScript thuần | REST backend |

Dù chọn framework nào, mã nguồn frontend nằm trong `web/`, còn mode của server, service Compose và target của Dockerfile đều tên là `frontend`.

Compose khởi động các dịch vụ phụ thuộc cho những component đã cài. Nếu chỉ chọn frontend, trỏ `FRONTEND_API` đến REST backend mà container có thể truy cập. Mặc định trong Compose là `http://host.docker.internal:8000`.

Trong khung rỗng, Compose vẫn khởi động MySQL cho `rest`, `grpc`, `consumer` và `worker`, nhưng cấu hình chưa khai báo database nên ứng dụng chưa kết nối tới MySQL; chỉ job `migrate` kết nối để áp dụng `deploy/migrations/`. Cột phụ thuộc trong bảng trên mô tả project `--example order`.

### Cổng trên máy khi chạy Compose

| Component | Cổng mặc định | Biến đổi cổng |
| --- | --- | --- |
| `rest` | `8000` | `<PREFIX>_HTTP_PORT` |
| `grpc` | `9000` | `<PREFIX>_GRPC_PORT` |
| `frontend-react`, `frontend-vue` hoặc `frontend-vanilla` | `3000` | `<PREFIX>_FRONTEND_PORT` |
| MySQL (khi có `rest`, `grpc`, `consumer` hoặc `worker`) | `13306` | `<PREFIX>_MYSQL_PORT` |

MySQL trong Compose là database của project khi phát triển trên máy; không cần mở thêm MySQL khác. `make test-mysql` khởi động riêng service này rồi chạy các test cần MySQL. File Compose chỉ dùng cho môi trường local, không dùng cho production.

Đặt biến trong môi trường hoặc trong file `.env` của Compose nếu cổng đang được dùng. Ví dụ, trong project `--example order`, đặt `ORDER_FRONTEND_PORT=3100` rồi truy cập frontend ở `http://127.0.0.1:3100`. Đặt các tùy chỉnh Compose trong `compose.override.yaml`. Nếu project dùng file Compose riêng, thêm `./compose.boilerplate.yaml` vào `include` để dùng các dịch vụ CLI sinh ra.

## 4. Xem, thêm và cập nhật component

Chạy trong project đã sinh hoặc một thư mục con của project.

```sh
go-fullstack list                      # [x] là đã cài, [ ] là chưa cài
go-fullstack add grpc worker           # thêm theo tên
go-fullstack add                       # chọn trong menu các component còn lại
go-fullstack update                    # cập nhật các component đã cài
go-fullstack update --dry-run          # xem trước file sẽ tạo hoặc sửa
go run ./cmd/server -h                 # xem các mode đã cài
```

`add` nhận tên cách nhau bằng dấu cách hoặc dấu phẩy. Lệnh ghi thêm mã và cấu hình cho component mới, cập nhật `.boilerplate.json` và có thể cập nhật `go.mod`, `go.sum` và `compose.boilerplate.yaml` khi thêm runtime. CLI giữ các file ứng dụng hiện có và báo lỗi nếu file mới bị trùng tên. Chạy lại `add` cho component đã cài là an toàn. Khi project đã có frontend, menu không còn bước chọn frontend và `add` từ chối frontend thứ hai.

Chọn `oauth2` cùng `rest` hoặc `grpc` khi tạo project, ví dụ
`go-fullstack new my-service --module example.com/my-service --components rest,oauth2`.
Với project đã có API, chạy `go-fullstack add oauth2`. Sau khi cài, đặt
`KRATOS_OAUTH2_ENABLED=true` và cấu hình issuer, audience và JWKS URL để bật
xác thực. Các giá trị này được khai báo trong `configs/oauth2.yaml`. Handler đọc `sub` và các scope của token bằng
`service.CallerFromContext`. [Cấu hình OAuth2](../scaffold/base/README.md#oauth2-for-rest-and-grpc)

Commit `.boilerplate.json` cùng các file được sinh để cả nhóm dùng chung danh sách component. Sau khi thêm runtime, chạy lại `docker compose up --build -d` để Compose cập nhật stack, hoặc khởi động lại các tiến trình chạy trực tiếp.

`go-fullstack update` dùng manifest `.boilerplate.json` để xác định component đã cài. Hiện lệnh này thêm Swagger UI cho project có `rest` nhưng chưa có Swagger, và giữ mặc định tắt. Lệnh giữ các handler, README và Compose override của project, đồng thời báo lỗi trước khi áp dụng nếu gặp xung đột. Có thể chạy lại lệnh.

`go-fullstack update --dry-run` liệt kê file sẽ tạo hoặc sửa và báo lỗi khi gặp xung đột. Chế độ này chỉ đọc project. Nếu một lần cập nhật trước còn dang dở, bản xem trước sẽ báo cần khôi phục giao dịch đó.

Sau khi cập nhật, chạy `<PREFIX>_SWAGGER_ENABLED=true docker compose up --build -d` để bật Swagger khi phát triển. [Swagger UI](http://127.0.0.1:8000/api/docs)

## 5. Chạy trực tiếp trong lúc phát triển

Trong project đã sinh, chạy mỗi mode trong một tiến trình riêng. Giá trị mặc định khi bỏ tên mode là component chạy được đầu tiên theo thứ tự checklist lúc tạo project. Dùng tên mode rõ ràng khi viết script.

Ví dụ với `rest` và `frontend-react` đã cài. Với project `--example order`, khởi động MySQL trong Compose và đặt `KRATOS_DATABASE_SOURCE` bằng các lệnh ở mục "Run components directly" trong README của project; DSN cần `parseTime=true&loc=UTC`. Khung rỗng chưa cần database. Sau đó chạy:

```sh
# Terminal 1
go run ./cmd/server rest -conf ./configs

# Terminal 2
make frontend
go run ./cmd/server frontend -conf ./configs
```

SPA chạy trực tiếp mặc định ở `127.0.0.1:3000` và gọi REST ở `127.0.0.1:8000`. Đặt `FRONTEND_ADDR` để đổi địa chỉ SPA hoặc `FRONTEND_API` để dùng REST backend khác. Kiểm tra readiness của REST bằng `curl -fsS http://127.0.0.1:8081/readyz` khi chạy trực tiếp với cấu hình mặc định.

Khi đang phát triển giao diện, bạn có thể dùng dev server của Vite thay cho bản build:

```sh
cd web
npm ci
npm run dev
```

Dev server chạy ở `http://localhost:5173`, tự nạp lại khi mã thay đổi và chuyển các request `/v1` đến `FRONTEND_API`, mặc định là `http://127.0.0.1:8000`.

Chạy `go test ./...` để kiểm tra project. Sau khi sửa protobuf, Ent hoặc Wire, dùng `make all` để sinh lại mã. `make test-frontend` và `make lint-frontend` chạy test và lint của frontend (cấu hình lint ở `web/eslint.config.mjs`). Nếu đã cài `rest` cùng một frontend và cần cập nhật SDK TypeScript trong `web/src/api/generated/` theo hợp đồng mới, chạy `make client-ts`.

## 6. Dùng Agent Harness Kit

Agent Harness Kit hướng dẫn Claude Code làm việc theo cấu trúc của project, gồm backend Go và frontend TypeScript. Mọi project mới đều có sẵn kit này; `add` và `update` không thay đổi các file của kit. Chạy `claude` từ thư mục gốc project; Claude Code tự nạp `.claude/` và `CLAUDE.md`.

Hãy mô tả tính năng bạn cần. Claude đi qua bốn bước và chờ bạn trả lời sau mỗi bước trong ba bước đầu:

| Bước | Skill | Kết quả | Bạn trả lời |
| --- | --- | --- | --- |
| 1 | `/brainstorm` | Câu hỏi, sau đó là các hướng làm kèm đề xuất; chưa sửa file nào | Chọn hướng |
| 2 | `/write-spec` | Spec trong `docs/specs/`, có bảng thay đổi theo từng lớp | Duyệt spec |
| 3 | `/write-plan` | Plan trong `docs/plans/`, mỗi task có file cần sửa, file mẫu và cách kiểm tra | Duyệt plan |
| 4 | `/implement-plan` | Mã và test, commit theo từng task trên nhánh riêng | |

Thay đổi nhỏ và rõ ràng được làm ngay, không cần spec hay plan. Nói "làm luôn" để bỏ qua các lần duyệt: test vẫn chạy, và Claude không commit nếu bạn không yêu cầu.

Khi làm giao diện mới cho `frontend-react` và `frontend-vue`, Claude mặc định dùng shadcn. Muốn dùng thư viện khác, hãy nêu tên trong yêu cầu, hoặc ghi vào mục "Project rules" của `CLAUDE.md` để áp dụng cho mọi yêu cầu. App đã có thư viện component thì giữ thư viện đó; app TypeScript thuần `frontend-vanilla` không dùng được shadcn.

Cách bật kiểm tra trước commit và cách lấy bộ kit mới hơn nằm trong [README mẫu](../scaffold/base/README.md#agent-harness-kit).

## Xử lý lỗi thường gặp

| Hiện tượng | Cách xử lý |
| --- | --- |
| Shell báo không tìm thấy `go-fullstack` | Thêm thư mục từ `go env GOBIN` vào `PATH`. Khi `GOBIN` trống, dùng `$(go env GOPATH)/bin`. |
| `no generated project found` khi chạy `list` hoặc `add` | Vào project đã tạo bằng CLI và kiểm tra `.boilerplate.json` còn ở thư mục gốc. |
| `already exists` khi chạy `new` | Chọn thư mục đích chưa tồn tại. |
| `unknown example` hoặc `example order requires` khi chạy `new` | `--example` chỉ nhận `order` và cần ít nhất một trong `rest`, `grpc`, `consumer`, `worker` hoặc một frontend. Bỏ cờ để dùng khung rỗng. |
| `a project has one frontend` khi chạy `new` hoặc `add` | Chỉ chọn một trong `frontend-react`, `frontend-vue`, `frontend-vanilla`. Muốn đổi framework thì tạo project mới. |
| `.boilerplate.json was created by an older go-fullstack version` | Project do CLI cũ tạo không được hỗ trợ. Dùng go-fullstack v0.2.0 cho project đó. |
| `already exists` khi chạy `add` | Kiểm tra file bị trùng mà CLI báo. So sánh và tích hợp theo cấu hình của project trước khi thử lại. |
| `generate protobufs` thất bại | Kiểm tra Make, Buf và Go trên `PATH`, rồi xem lỗi plugin hoặc tải dependency trong output. |
| `project is locked` hoặc phiên `add` trước bị ngắt | Đợi lệnh đang chạy kết thúc. Nếu tiến trình đã dừng, chạy lại `go-fullstack add` để CLI khôi phục từ journal trong `.boilerplate.lock/`. |
| CLI báo có backup từ phiên bản cũ | Kiểm tra và khôi phục backup trước khi dọn lock cũ. Nếu CLI báo một file đã được sửa sau khi sinh, giữ bản chỉnh sửa và xử lý file được nêu trước khi thử lại. |
| SPA tải được nhưng gọi API lỗi | Xem log REST, kiểm tra API đã sẵn sàng và `FRONTEND_API` trỏ đến địa chỉ phù hợp với nơi Go frontend đang chạy. |

README trong project được sinh có thêm cấu hình và lệnh cho từng runtime. Xem [README mẫu](../scaffold/base/README.md) nếu bạn muốn đọc trước khi tạo project.
