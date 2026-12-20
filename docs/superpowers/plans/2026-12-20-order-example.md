# Ví dụ Order thay cho Todo — Kế hoạch triển khai

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task.

**Goal:** Thay overlay Todo bằng overlay Order + Inventory (`--example order`), cùng harness, evals, CI và tài liệu.

**Architecture:** Overlay `scaffold/examples/order` phủ lên `scaffold/base`. Order được xây cạnh Todo (Task 2-7) để mỗi commit vẫn xanh, rồi Todo bị xóa ở Task 8. Mọi chuyển trạng thái do usecase thực hiện; sự kiện đi qua một outbox; saga Temporal gọi usecase.

**Tech Stack:** Go/Kratos, Ent + Atlas (MySQL), protobuf/buf, Wire, franz-go (Kafka), Temporal SDK, OAuth2, 3 SPA (vanilla/React/Vue), TypeScript SDK.

**Spec:** docs/superpowers/specs/2026-12-20-order-example-design.md (đã duyệt 20/12/2026, kể cả mục "Quyết định bổ sung"). Spec là nguồn quyền; xung đột trong plan giải quyết theo spec.

## Global Constraints
- Quy ước repo: AGENTS.md (CLAUDE.md là symlink). File Go overlay đuôi `.go.tmpl`, gofmt sạch; mã sinh tự động (`*.pb.go`, Ent, `wire_gen.go`, OpenAPI, TypeScript SDK) sinh lại trong project vật chất hóa (`make example-order DIR=...`) rồi chép về, không sửa tay. File dùng chung sửa ở `scaffold/base`, không chép vào overlay. `go.mod`/`go.sum` ở gốc là pin; `internal/tools/tools.go` phải còn đủ import.
- Layering DTO/DO/PO (AGENTS.md). Tên: `Order`, `OrderRepo`, `OrderUsecase`, `OrderService`, lỗi `Err<Resource><Cause>`; PO nằm trong `internal/data`.
- Tiền là `int64` đơn vị nhỏ nhất của VNĐ. ID là UUIDv7.
- Mỗi tính năng đúng một mẫu, một chỗ (xem bảng "Luồng và vị trí từng tính năng" trong spec). Không thêm tính năng ngoài spec (không khuyến mãi, cổng thanh toán, vận chuyển).
- Project `none` sinh ra không được đổi từng byte so với trước plan (BASE của plan này); project `order` đủ 9 component phải qua `go vet`, `go test` (có MySQL), `go-arch-lint` v1.19.3, `gofmt -l`, không drift sau `make generate`.
- Root: `go build ./... && go vet ./... && go test ./...` xanh sau mỗi commit; `make test-skeleton` xanh. Không push. Không commit bí mật; cấu hình dùng giá trị giả.
- Tài liệu tiếng Việt dùng câu đầy đủ; `vietnamizer` chưa cài nên ghi trong báo cáo là chưa biên tập.

## Review Focus
- Hai đường đổi trạng thái cho cùng một việc (activity ghi `status` trực tiếp, hoặc service gọi repo thay vì usecase).
- Khách A đọc/hủy/trả tiền đơn của khách B qua REST, gRPC hoặc `WatchOrder`.
- Giữ hàng hoặc trả hàng chạy hai lần (event giao lại, activity retry) làm lệch `reserved`.
- Cập nhật đồng thời cùng một đơn hoặc cùng một sku (khóa lạc quan, `reserved` âm, bán quá tồn).
- Mất sự kiện `PLACED` hoặc `context.Background()` làm đứt trace; sự kiện ghi ngoài transaction.

## Tasks

### Task 1: Đổi tên hạ tầng `todo` → `order` (nội dung overlay còn là Todo)
**Files:** `scaffold/examples/todo/` → `scaffold/examples/order/` (git mv, chưa đổi nội dung); `scaffold/embed.go`; `internal/project/*` và `internal/cli/*` (cờ `--example order`, bỏ `todo`; bỏ quy tắc "không có khóa `example` = Todo"; `todoAPITests` → `exampleAPITests`; tiền tố Compose của ví dụ `ORDER`); `scripts/example_todo*.go` → `example_order*.go`, `scripts/harness_examples*.go` (đường dẫn overlay mới; nguồn harness vẫn là các file Todo tới Task 8); `Makefile` (`example-order`); `.github/workflows/go.yml` (job `example-order`); `.gitattributes`, `.gitignore`; tài liệu nhắc tên cờ/target (README, AGENTS.md, docs/cli.md, README overlay, `docs/` ngoài `superpowers/`); các test `skeleton_*`, overlay, drift (`TestRootTreeHasNoTodo` → `TestRootTreeHasNoOrder` quét từ khóa Order).
**Interfaces:** Produces: CLI `go-fullstack new X --example order`; `make example-order [DIR=]`; `go run ./scripts example_order materialize <dir>`; overlay logical root `scaffold/examples/order`.
- [ ] Đổi tên, sửa tham chiếu; project vật chất hóa vẫn chứa mã Todo nhưng gọi bằng `--example order` (ghi chú tạm trong README overlay: "nội dung Todo được thay dần, xem plan").
- [ ] Test: `--example todo` bị từ chối với thông báo liệt kê giá trị hợp lệ; project `none` không đổi từng byte so với BASE; `add`/`update` theo khóa `example` mới.
- [ ] Verify: root build/vet/test, `make test-skeleton`, `make example-order` rồi vet+test trong project, `harness_examples --check`, YAML hợp lệ, `git grep -in "example.todo\|example_todo\|examples/todo"` ngoài `docs/superpowers` sạch.
- [ ] Commit `refactor: rename the Todo example to order`.

### Task 2: Hợp đồng API và lược đồ lưu trữ của Order
**Files (trong overlay `order`):** Create `api/order/v1/{order.proto,inventory.proto,error_reason.proto,order_event.proto}` và mã sinh `*.pb.go.tmpl`, `*_grpc.pb.go.tmpl`, `*_http.pb.go.tmpl`; `openapi.yaml`; Ent schema `order`, `order_line`, `inventory_item`, `stock_reservation`, mở rộng `outbox` nếu cần, mã Ent sinh ra, migration và `atlas.hcl`; `buf` config nếu cần.
**Interfaces:** Produces: các RPC, message và enum đúng mục "API" của spec (`OrderService`: CreateOrder, GetOrder, ListOrders, CancelOrder, PayOrder, WatchOrder; `InventoryService`: GetInventoryItem, ListInventoryItems, AdjustStock; enum `OrderStatus`, `CancelReason`, `OrderEventType`; lý do lỗi `ORDER_NOT_FOUND`, `ORDER_INVALID_TRANSITION`, `ORDER_OUT_OF_STOCK`, `ORDER_VERSION_CONFLICT`, `INVENTORY_NOT_FOUND`, `INVENTORY_INVALID_ADJUSTMENT`); cột `version`; ràng buộc duy nhất `(order_id, sku)` trên `stock_reservations`; `unit_price` trên `inventory_items`.
- [ ] Viết proto theo AIP (field behavior, HTTP binding như Todo); `customer_id` là output only; chạy sinh code trong project vật chất hóa, chép bản sinh về overlay.
- [ ] Verify: CI-style so sánh bản sao `*.pb.go.tmpl`/`openapi.yaml` với bản sinh mới, Ent drift sạch, `make generate` không drift.

### Task 3: Tầng biz của Order và Inventory
**Files:** overlay `internal/biz/{order.go,order_test.go,inventory.go,inventory_test.go,order_event.go}.tmpl`, `biz.go` ProviderSet.
**Interfaces:** Consumes: Task 2 (enum lỗi). Produces (đúng tên): DO `Order`, `OrderLine`, `InventoryItem`, `StockReservation`; phương thức chuyển trạng thái trên `Order` (một bảng chuyển duy nhất, lỗi `ErrOrderInvalidTransition`); `OrderRepo`, `InventoryRepo` (kèm thao tác trong transaction qua giao diện transaction theo `references/resources-and-transactions.md`); `OrderUsecase{Create,Get,List,Cancel,Pay,Reserve,Fulfill,ExpireStale}`, `InventoryUsecase{Get,List,Adjust,Reserve,Release}`; `OrderEventPublisher`, `OrderWorkflowStarter`, `OrderWorkflowSignaler`; `ListOption` helpers; tên workflow `OrderFulfillmentWorkflowName`.
- [ ] Test trước: bảng chuyển trạng thái đầy đủ (mọi cặp), tính tổng, khả dụng = `on_hand - reserved`, `Create` lấy giá từ Inventory và đóng băng, `INVENTORY_NOT_FOUND` ở Create, `Cancel` của khách chỉ khi `PENDING`/`RESERVED`; fake repo/publisher/signaler.
- [ ] Verify: test biz trong project vật chất hóa; archtest/lint-arch xanh.

### Task 4: Tầng data (repo, giao dịch, outbox)
**Files:** overlay `internal/data/{order.go,inventory.go,order_event.go,...}.tmpl` và test (kể cả MySQL), `data.go` ProviderSet; tái sử dụng cơ chế outbox/relay hiện có của Todo nếu tổng quát hóa được, nếu không thì cùng một cơ chế mới cho `OrderEvent`, không để hai cơ chế song song sau Task 8.
**Interfaces:** Consumes: Task 3. Produces: hiện thực `OrderRepo`, `InventoryRepo`, `OrderEventPublisher` (ghi outbox trong cùng transaction với đổi trạng thái), starter và signaler Temporal (workflow id = order id), `NewOrderRepo(d *Data) biz.OrderRepo` kiểu constructor trả interface.
- [ ] Test trước: khóa lạc quan (`UPDATE ... WHERE version`) trả `ErrOrderVersionConflict`; giữ hàng idempotent và không bán quá tồn dưới hai goroutine; trả hàng idempotent; mỗi đổi trạng thái ghi đúng một event cùng transaction (rollback thì không có event); lỗi driver ánh xạ sang lỗi biz.
- [ ] Verify: `go test` trong project có MySQL (như job `example-todo`).

### Task 5: Service, server, OAuth2 và wiring REST/gRPC
**Files:** overlay `internal/service/{order.go,inventory.go}*.tmpl` + test, `internal/server/*` (đăng ký service, scope), `cmd/server/components/{rest,grpc}/*` (Wire + `wire_gen.go.tmpl` sinh lại), config.
**Interfaces:** Consumes: Task 2-4. Produces: `OrderService` (convert DTO↔DO, parse AIP, kiểm tra quyền sở hữu: `customer_id` = subject của token, `orders.admin` thấy tất cả), `InventoryService`, `WatchOrder` (truy vấn DB theo chu kỳ, kết thúc ở trạng thái cuối), 5 scope `inventory.read|write`, `orders.read|write|admin` theo ánh xạ method→scope của Todo.
- [ ] Test trước: khách A không GET/Cancel/Pay/Watch đơn của B (REST và gRPC) → NOT_FOUND; admin thấy tất cả; thiếu scope bị từ chối ở cả HTTP và gRPC (đổi bộ `oauth2_*_test`); ListOrders filter `status`, order_by, phân trang; PayOrder và CancelOrder gọi signaler qua usecase.
- [ ] Verify: test service/server, drift Wire, `make generate`.

### Task 6: Consumer, workflow Temporal và cronjob
**Files:** overlay `internal/service/{order_event.go,order_workflow.go}.tmpl` + test, `cmd/server/components/{consumer,worker,cronjob}/*` (Wire, `wire_gen.go.tmpl`), config (topic, TTL, hạn thanh toán, chu kỳ cron).
**Interfaces:** Consumes: Task 3-5. Produces: `OrderEventHandler` (chỉ `PLACED` khởi động workflow; loại khác bỏ qua tường minh; giải mã sai → `kafka.Permanent`; idempotent); `OrderFulfillmentWorkflow(ctx, orderID)` tất định: ReserveStock → chờ `payment-received` | `cancelled` | hết hạn → FulfillOrder; bù trừ gọi `InventoryUsecase.Release` rồi `OrderUsecase.Cancel` (lý do `OUT_OF_STOCK`/`PAYMENT_TIMEOUT`/`CUSTOMER`); activity chỉ gọi usecase; tác vụ cron `ExpireStaleOrders` gọi `OrderUsecase.ExpireStale` (hủy `PENDING` quá TTL, lý do `EXPIRED`, chạy lại không đổi kết quả).
- [ ] Test trước: workflow bằng test suite của SDK ba đường (thành công; hết hàng; hết hạn thanh toán có trả hàng) cộng đường khách hủy; handler idempotent (giao lại không đổi kết quả) và bỏ qua bốn loại event còn lại; cron hủy đúng đơn quá TTL, bỏ qua đơn mới, chạy hai lần như một; trace `ctx` được truyền (không `context.Background()`).
- [ ] Verify: test trong project; archtest; `make generate` không drift.

### Task 7: Ba giao diện web và TypeScript SDK
**Files:** overlay `web/{frontend,frontend-react,frontend-vue}/src/*`, `web/.lint/*` test, `clients/typescript/generated/*` (sinh lại), `internal/server/spa*` nếu có Todo cứng.
**Interfaces:** Consumes: `openapi.yaml` Task 2. Produces: ba màn hình trong mỗi SPA: danh sách đơn (lọc theo trạng thái, phân trang), form đặt đơn (chọn `sku`, `quantity`), chi tiết đơn (nút trả tiền/hủy, polling `GetOrder` vài giây một lần và dừng ở trạng thái cuối); tiền hiển thị `1.234.567 VNĐ`.
- [ ] Verify: lint cả ba SPA, test `.lint`, TypeScript SDK drift, build; không còn tham chiếu `todo` trong web.

### Task 8: Xóa Todo, harness, evals, CI và tài liệu
**Files:** xóa mọi file Todo còn lại trong overlay (kể cả các file ngưng hoạt động Keycloak/rollout/observability gắn API Todo); `scripts/harness_examples.go` (liệt kê tường minh file Order) và thư mục harness `references/examples/todo` → `examples/order` ở cả hai root (Claude Code, Codex); tạo `references/pattern-map.md` (bảng "việc người dùng nhờ → file mẫu", ghi rõ gRPC bidi stream không có mẫu và `WatchOrder` chỉ gRPC) và liên kết từ `add-a-resource.md`; test "bản đồ không lệch" (mọi file trong bảng tồn tại); `evals/*` đổi Todo→Order; `.github/workflows/go.yml`; README, AGENTS.md, docs/cli.md, README overlay, README harness, `docs/` (trừ `docs/superpowers` lịch sử); README `demos/` ghi demo chưa theo kịp.
- [ ] Verify (nghiệm thu cuối): root `go build/vet/test ./...`; `make test-skeleton`; `make example-order` (9 component) vet+test+MySQL, `go-arch-lint`, `gofmt -l`, drift ent/wire/protobuf/OpenAPI/SDK; `harness_examples --check`; project `none` giống từng byte BASE; `git grep -in todo` ngoài `docs/superpowers` và `go.mod/go.sum` chỉ còn chỗ có chủ ý (liệt kê trong báo cáo); YAML hợp lệ.
- [ ] Commit theo từng khu vực.
