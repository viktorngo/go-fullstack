# Ví dụ Order thay cho Todo — thiết kế

**Ngày:** 20/12/2026. **Trạng thái:** chờ người dùng duyệt.

## Mục đích

Project sinh ra mặc định không có code nghiệp vụ. Người dùng nhờ AI viết code (vibe coding) và hầu như không đụng vào code. AI học cách làm đúng từ một ví dụ tham chiếu: Agent Harness Kit đã chứa mã Todo trong `references/examples/`, còn `--example todo` sinh một project chạy được từ chính mã đó.

Todo là ví dụ gượng: một resource, không có vòng đời trạng thái, không có quan hệ giữa các aggregate, Temporal chỉ là bộ hẹn giờ, cronjob không có việc tự nhiên. AI học từ nó một mẫu nghèo, và khi gặp việc thật (đặt hàng, tồn kho, hoàn tác) nó phải tự bịa.

Thiết kế này thay Todo bằng miền **đơn hàng và tồn kho** (Order và Inventory). Người dùng đã chọn hướng này và xác nhận người đọc chính là AI (20/12/2026). Người dùng cũng đã bỏ ràng buộc tương thích với dự án cũ.

## Mục tiêu, không mục tiêu, phản mục tiêu

**Mục tiêu**
- Mỗi tính năng của stack có đúng một mẫu rõ ràng, ở một chỗ nghiệp vụ tự nhiên, để AI tìm và bắt chước đúng.
- Một bảng chỉ đường "việc người dùng nhờ → file mẫu cần đọc" nằm trong harness.
- Mọi hàng rào hiện có (arch lint, archtest, test từng tầng, CI `example-*`) vẫn áp dụng cho ví dụ mới.

**Không mục tiêu**
- Không làm sản phẩm bán hàng thật: không giá khuyến mãi, không nhiều loại tiền, không cổng thanh toán thật, không vận chuyển.
- Không giữ Todo, không giữ cờ `--example todo`, không giữ quy tắc "project cũ không có khóa `example` được coi là Todo".
- Không thay đổi `scaffold/base` (khung rỗng) ngoài những gì ví dụ buộc phải có.

**Phản mục tiêu** (thất bại dù chạy được)
- Ví dụ phình ra: AI bắt chước cả phần thừa. Mỗi dòng nghiệp vụ phải phục vụ một mẫu có tên trong bảng chỉ đường.
- Hai mẫu khác nhau cho cùng một việc (ví dụ hai cách phát sự kiện).

## Hướng đã cân nhắc

| Hướng | Ưu | Nhược |
|---|---|---|
| **A. Thay Todo bằng Order + Inventory (đã chọn)** | Phủ đủ tính năng một cách tự nhiên; một bộ code duy nhất để bảo trì | Nhiều code hơn Todo; cần bảng chỉ đường và test làm hàng rào |
| B. Giữ Todo, làm giàu thêm | Ít việc nhất | Vẫn gượng; AI học mẫu nhân tạo |
| C. Giữ Todo nhỏ và thêm Order nâng cao | AI có mẫu tối giản | Hai overlay, hai bộ test; phần CRUD của Order đã đủ làm mẫu tối giản |

## Miền nghiệp vụ

Hai aggregate, một resource phụ trợ nằm trong Inventory:

**Order** (`order.v1.Order`)
- Trường: `id` (UUIDv7), `customer_id` (lấy từ token, không nhận từ client), `lines[]` (`sku`, `quantity`, `unit_price`), `total` (tính ở biz), `status`, `cancel_reason`, `created_at`, `updated_at`, `version`.
- Tiền là số nguyên đơn vị nhỏ nhất của VNĐ (`int64`, không có phần thập phân). Giao diện hiển thị theo định dạng `1.234.567 VNĐ`.
- Vòng đời, định nghĩa trong DO bằng bảng chuyển trạng thái; mọi chuyển trạng thái đi qua một phương thức của DO, không ai ghi trực tiếp `status`:

```
PENDING ──reserve ok──► RESERVED ──payment──► PAID ──fulfill──► FULFILLED
   │                       │                    
   └─ out of stock ──┐     └─ payment timeout ─┐
                     ▼                         ▼
                  CANCELLED (cancel_reason: OUT_OF_STOCK | PAYMENT_TIMEOUT | EXPIRED | CUSTOMER)
```
Khách hàng chỉ được hủy khi `PENDING` hoặc `RESERVED`. Chuyển trạng thái không hợp lệ trả `ErrOrderInvalidTransition`.

**Inventory** (`order.v1.InventoryItem`, khóa là `sku`)
- Trường: `sku`, `on_hand`, `reserved`, `version`. Khả dụng = `on_hand - reserved`, tính ở biz.
- Resource phụ trợ `StockReservation(order_id, sku, quantity)` với ràng buộc duy nhất `(order_id, sku)`. Đây là khóa idempotency của saga: giữ hàng và trả hàng hai lần cho cùng một đơn là no-op.

## API (DTO, trong `api/order/v1/`)

- `OrderService`: `CreateOrder` (đặt đơn), `GetOrder`, `ListOrders` (AIP: filter theo `status`, sắp xếp theo `created_at`, phân trang), `CancelOrder`, `PayOrder` (mô phỏng xác nhận thanh toán, không có cổng thật), `WatchOrder` (server stream trạng thái một đơn).
- `InventoryService`: `GetInventoryItem`, `ListInventoryItems` (AIP), `AdjustStock` (đặt lại `on_hand`, dành cho nhân viên).
- `error_reason.proto`: `ORDER_NOT_FOUND`, `ORDER_INVALID_TRANSITION`, `ORDER_OUT_OF_STOCK`, `ORDER_VERSION_CONFLICT`, `INVENTORY_NOT_FOUND`, `INVENTORY_INVALID_ADJUSTMENT`. Biz dựng lỗi `Err<Resource><Cause>` đúng quy ước hiện có.
- Sự kiện: `order.v1.OrderEvent` (loại `PLACED | RESERVED | PAID | FULFILLED | CANCELLED`, `order_id`, `status`, `occurred_at`). Topic khóa theo `order_id` để thứ tự của một đơn được giữ.
- Bỏ stream hai chiều `SyncTodos`: ví dụ không có nghiệp vụ tự nhiên cho nó. Mất mẫu bidi stream; người xây ghi rõ trong bảng chỉ đường rằng gRPC bidi stream không có mẫu trong ví dụ.

## Luồng và vị trí từng tính năng

| Tính năng | Chỗ nó xuất hiện | Mẫu AI học |
|---|---|---|
| CRUD + AIP list/filter/order/pagination | `ListOrders`, `ListInventoryItems` | `filtering`/`ordering`/`pagination`, `ListOption` ở biz, dịch sang Ent ở data |
| Vòng đời trạng thái trong DO | `Order` | Bảng chuyển trạng thái, lỗi có kiểu, không ghi `status` trực tiếp |
| Giao dịch cắt ngang aggregate | `CreateOrder` ghi `orders` + `outbox` trong một transaction; `ReserveStock` ghi `inventory` + `stock_reservations` | Theo `references/resources-and-transactions.md`: biz khai báo giao diện transaction, data hiện thực |
| Khóa lạc quan | `version` trên Order và Inventory | `UPDATE ... WHERE version = ?`, ánh xạ sang `ErrOrderVersionConflict` |
| Outbox → Kafka | `OrderPlaced` ghi cùng transaction với đơn, relay phát lên topic | Một nơi duy nhất phát sự kiện; metrics của outbox |
| Consumer idempotent | Handler `OrderEventHandler` nhận `PLACED`, khởi động workflow | Giải mã sai → `kafka.Permanent`; xử lý hai lần không gây hại |
| Temporal saga có bù trừ | `OrderFulfillmentWorkflow`: giữ hàng → chờ tín hiệu `payment-received` hoặc hết hạn → xác nhận → hoàn thành; thất bại thì trả hàng và hủy | Workflow tất định, activity chỉ gọi usecase, workflow id = order id, tín hiệu từ biz qua interface `OrderWorkflowSignaler` |
| Cronjob | `ExpireStaleOrders`: hủy đơn `PENDING` quá TTL mà workflow chưa bao giờ chạy | Lưới an toàn khi mất sự kiện; chạy lại được, lọc theo thời gian, dùng cùng usecase `CancelOrder` |
| Server stream | `WatchOrder` | Đẩy thay đổi trạng thái theo từng đơn |
| OAuth2 scope + quyền theo dòng | `orders.read`, `orders.write`, `inventory.write`; khách chỉ thấy đơn của mình (`customer_id` = subject của token) | Scope ở tầng server, kiểm tra quyền sở hữu ở service trước khi gọi usecase; nhân viên có scope riêng để xem mọi đơn |
| Tracing xuyên suốt | HTTP → outbox → Kafka → consumer → Temporal | Luôn truyền `ctx` xuống, không `context.Background()` |
| Giao diện web (3 SPA) | Danh sách đơn có lọc theo trạng thái, form đặt đơn, trang chi tiết có nút trả tiền/hủy và trạng thái cập nhật trực tiếp | Dùng TypeScript SDK sinh từ OpenAPI |

Lý do cronjob không trùng với workflow: workflow lo hết hạn thanh toán của đơn đã được tiếp nhận (`RESERVED`); cron lo đơn `PENDING` mà sự kiện bị mất nên workflow chưa từng khởi động. Đây là cách dùng đúng của cả hai.

## Tầng và tên (theo hợp đồng hiện có trong AGENTS.md)

- biz: `Order`, `OrderLine`, `InventoryItem`, `StockReservation`; usecase `OrderUsecase`, `InventoryUsecase`; repo `OrderRepo`, `InventoryRepo`; `OrderEventPublisher`, `OrderWorkflowSignaler`, `OrderWorkflowStarter`; lỗi `ErrOrder*`, `ErrInventory*`.
- data: PO của Ent (`orders`, `order_lines`, `inventory_items`, `stock_reservations`, `outbox`), `newOrder`/`toBiz`, publisher trên producer chung trong `*Data`, outbox relay, starter/signaler Temporal.
- service: `OrderService`, `InventoryService`, `OrderEventHandler`, `OrderFulfillmentWorkflow`, activities, tác vụ cron; `convertOrder`.
- Không thêm gì ngoài danh sách này trừ khi một mẫu trong bảng ở trên cần.

## Kiểm thử (hàng rào cho AI)

Giữ cùng cấu trúc test hiện có và thêm bắt buộc:
- biz: bảng chuyển trạng thái (mọi cặp hợp lệ và không hợp lệ), tính tổng, khả dụng tồn kho.
- data: repo trên MySQL (khóa lạc quan, giữ hàng idempotent, giữ hàng khi không đủ), outbox cùng transaction.
- service: ownership (khách A không đọc được đơn của khách B), AIP list, handler consumer idempotent và `kafka.Permanent`.
- Temporal: dùng test suite của SDK cho ba đường: thành công, hết hàng, hết hạn thanh toán có trả hàng.
- Cron: hủy đúng đơn quá hạn, bỏ qua đơn có workflow, chạy hai lần không đổi kết quả.
- OAuth2: bộ test scope trên HTTP và gRPC hiện có, đổi sang scope mới.
- Một test dạng "bản đồ không lệch": mọi file ghi trong bảng chỉ đường phải tồn tại.

## Phạm vi thay đổi trong repo

- Đổi tên overlay `scaffold/examples/todo` → `scaffold/examples/order`, thay toàn bộ nội dung Todo (proto, Ent, migration, biz/data/service/server, config, ba SPA, TypeScript SDK sinh lại, README overlay và `README.md.tmpl`).
- CLI: cờ `--example order`; bỏ `todo`; `.boilerplate.json` giữ khóa `example`; bỏ quy tắc "project cũ không có khóa → Todo". Tiền tố biến môi trường Compose của ví dụ là `ORDER`. `renderComposeFor`, `todoAPITests`, mọi chỗ trong `internal/project` có từ Todo được đổi theo.
- Harness: `references/examples/todo` → `references/examples/order` (cả hai root Claude Code và Codex); `scripts/harness_examples.go` liệt kê tệp tường minh (không glob); thêm `references/pattern-map.md` (bảng chỉ đường) và liên kết từ `add-a-resource.md`.
- Test repo: `TestRootTreeHasNoTodo` → `TestRootTreeHasNoOrder`; các test overlay, drift, harness được đổi theo.
- `scripts/example_todo.go` → `example_order.go`; `make example-todo` → `make example-order`; job CI `example-todo` → `example-order`; mọi tài liệu (`README.md`, `AGENTS.md`/`CLAUDE.md`, `docs/cli.md`, README overlay, README harness).
- `evals/`: các case và dữ liệu thử có tham chiếu Todo được chuyển sang Order (project-explorer, project-implementer, project-reviewer). Người xây liệt kê trước các chỗ có từ Todo.
- Các file ngưng hoạt động gắn với API Todo (e2e Keycloak, rollout Kubernetes, test observability) bị xóa khỏi overlay; README ghi rõ các demo `demos/` đó chưa theo kịp. Việc nối lại demo nằm ngoài phạm vi.

## Ràng buộc

- Không sửa nội dung `scaffold/base` để chiều ví dụ; nếu buộc phải sửa, sửa ở base cho mọi project và nói rõ trong báo cáo.
- File Go trong overlay đuôi `.go.tmpl`, gofmt sạch (`TestOverlayGoIsFormatted`); mã sinh tự động (`*.pb.go`, Ent, `wire_gen.go`, OpenAPI, TypeScript SDK) sinh lại trong project vật chất hóa rồi chép về, không sửa tay.
- Mọi project sinh ra (tối thiểu: `order` đủ 9 component) phải qua `go vet`, `go test`, `go-arch-lint`, `gofmt -l`, không drift sau `make generate`; project `none` không đổi từng byte so với trước thay đổi này.
- Không push, không commit khóa hay bí mật; cấu hình dùng giá trị giả.
- Tài liệu tiếng Việt dùng câu đầy đủ; `vietnamizer` chưa cài nên bước biên tập chưa làm.

## Quyết định bổ sung sau builder check (lựa chọn của tác giả thiết kế, người dùng có thể sửa)

1. **Ai đổi trạng thái.** Mọi chuyển trạng thái chỉ do usecase thực hiện; activity của workflow chỉ gọi usecase, không ghi trạng thái. `PENDING → RESERVED` do activity `ReserveStock` (gọi `OrderUsecase.Reserve`). `PayOrder`: usecase kiểm tra và đổi sang `PAID` trong transaction, ghi sự kiện, rồi gửi tín hiệu `payment-received` qua `OrderWorkflowSignaler`; workflow chỉ dùng tín hiệu để thoát khỏi bước chờ. `CancelOrder` của khách (khi `PENDING` hoặc `RESERVED`): usecase hủy trong transaction, ghi sự kiện, gửi tín hiệu `cancelled`; workflow nhận tín hiệu thì chạy activity trả hàng rồi kết thúc. `RESERVED → CANCELLED` do hết hạn thanh toán: workflow gọi `OrderUsecase.Cancel` rồi `ReleaseStock`. `PAID → FULFILLED` tự động ngay sau thanh toán, là activity `FulfillOrder` (không có bước thủ công). Trả hàng nằm ở một chỗ: `InventoryUsecase.Release`, idempotent theo `(order_id, sku)`.
2. **Sự kiện.** Cả năm loại `OrderEvent` đều đi qua cùng một outbox, ghi trong cùng transaction với lần đổi trạng thái; không có đường phát thứ hai. Chỉ `PLACED` có consumer (khởi động workflow); bốn loại còn lại phục vụ `WatchOrder` và bên ngoài đăng ký topic, và consumer trong ví dụ bỏ qua chúng một cách tường minh (test kiểm tra).
3. **`WatchOrder`.** Nguồn thay đổi là truy vấn DB theo chu kỳ trên mỗi stream (đúng khi chạy nhiều replica, không cần pub/sub trong tiến trình hay đọc Kafka). Kratos HTTP không có server stream thật, nên `WatchOrder` chỉ có trên gRPC; ba SPA cập nhật trạng thái bằng polling `GetOrder` mỗi vài giây và dừng khi đơn ở trạng thái cuối. TypeScript SDK sinh từ OpenAPI không phủ stream, và bảng chỉ đường ghi rõ điều này.
4. **Giá và danh mục.** `InventoryItem` có thêm `unit_price` và là danh mục hàng duy nhất; client chỉ gửi `sku` và `quantity`, biz lấy giá từ Inventory và đóng băng vào `OrderLine` lúc đặt. `AdjustStock` tạo `InventoryItem` nếu chưa có. `INVENTORY_NOT_FOUND` trả ngay ở `CreateOrder` khi `sku` không tồn tại; thiếu hàng chỉ xảy ra ở bước giữ hàng. Migration không seed; test tự dựng dữ liệu, và README của ví dụ có lệnh `AdjustStock` mẫu để có hàng chạy thử.
5. **Scope.** `inventory.read`, `inventory.write`, `orders.read`, `orders.write`, `orders.admin` (nhân viên xem và hủy mọi đơn). Token cho test do bộ test scope hiện có tự ký bằng khóa giả; luồng đăng nhập cho dev, cùng SPA gắn token, vẫn như Todo hiện nay (SPA chạy với oauth2 tắt theo mặc định) và nằm ngoài phạm vi của thiết kế này.
6. **Cron.** Chỉ dựa vào TTL: activity đầu tiên của workflow chuyển `PENDING` sang `RESERVED` hoặc `CANCELLED` ngay sau khi nhận sự kiện, nên đơn `PENDING` già hơn TTL (đặt lớn hơn nhiều so với độ trễ đó, đo bằng cấu hình) nghĩa là workflow chưa từng chạy. Cron gọi cùng `OrderUsecase.Cancel` với lý do `EXPIRED`. Không hỏi Temporal. Test "bỏ qua đơn mới" kiểm tra bằng cách đặt thời gian tạo.

## Để người xây quyết

- Tên chính xác của các trường phụ, kích thước trang mặc định, TTL của cron và thời hạn thanh toán (đặt trong config, giá trị ngắn khi chạy test).
- Cách dựng transaction cắt ngang repo cụ thể theo `resources-and-transactions.md`.
- Giao diện SPA chi tiết (bố cục, thành phần), miễn có đủ ba màn hình đã nêu.
- Thứ tự sinh code: proto → Ent → biz → data → service → server → web → harness → evals.
