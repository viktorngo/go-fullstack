# Một frontend trong `web/`, Agent Harness luôn được cài — thiết kế

**Ngày:** 26/12/2026. **Trạng thái:** người dùng đã duyệt ngày 26/12/2026.

Mục nào ghi *(đề xuất)* là lựa chọn của người viết, được duyệt cùng tài liệu chứ không phải yêu cầu riêng của người dùng. Phần còn lại là yêu cầu của người dùng hoặc hệ quả trực tiếp của nó.

## Mục đích

CLI hiện cho chọn cùng lúc `frontend`, `frontend-react` và `frontend-vue`. Khi đó project có ba SPA cùng chức năng, ba cổng, ba stage Docker, và không có gì cho biết app nào là app chính. Người dùng gọi đây là tình trạng "không biết chuyện gì xảy ra".

Cấu trúc frontend cũng chịu ảnh hưởng của việc phải chứa ba app:

- App nằm ở `web/<app>`, tsconfig chung ở `web/`, ESLint là một package riêng ở `web/.lint`, SDK ở `clients/typescript`. Muốn chạy một app phải ghép bốn nơi.
- Ví dụ Order import ngược ra ngoài app (`../../orders.js`), nên Dockerfile phải copy từng file lẻ.
- Không có `npm run dev`. React không có `vite.config.ts`.

Agent Harness là phần hướng dẫn Claude Code làm đúng cấu trúc project, nhưng người dùng phải nhớ chọn nó.

## Mục tiêu, không mục tiêu, phản mục tiêu

**Mục tiêu**
- Mỗi project có nhiều nhất một frontend. CLI không cho tạo ra trạng thái khác.
- `web/` là một app Vite thông thường: vào thư mục, chạy `npm ci`, `npm run dev`.
- App, lint và SDK TypeScript đều nằm trong `web/`. Project chỉ có backend không có SDK TypeScript.
- `go-fullstack new` luôn cài Agent Harness.

**Không mục tiêu**
- Không hỗ trợ project tạo bằng v0.2.0 trở về trước: không chuyển đổi, không giữ tên cũ.
- Không có lệnh đổi framework sau khi tạo project.
- Không cài sẵn Tailwind, shadcn, router hay thư viện quản lý state. Harness vẫn hướng dẫn cài shadcn khi cần.
- Không đổi giao diện hay nghiệp vụ của ví dụ Order.
- Không sửa `demos/`, spec và plan cũ. Không phát hành phiên bản trong đợt này.

**Phản mục tiêu** (thất bại dù chạy được)
- Project React còn dấu vết của Vue, hoặc ngược lại: dependency, parser, file cấu hình.
- Project mới chưa có proto mà `npm run build`, `npm test` hoặc `npm run lint` đã lỗi.
- Cả ba framework cùng tồn tại trong template nhưng CI chỉ kiểm tra một.

## Ràng buộc

- `scaffold/base` không được nhắc tới Order hay todo (`TestRootTreeHasNoOrder`, `TestRootTreeHasNoTodo`).
- Không sửa tay file generated; cập nhật theo quy trình trong `CLAUDE.md`.
- `go-fullstack add` không ghi đè file người dùng đã có. Trùng file thì báo lỗi và không ghi gì.
- Stage cuối của `Dockerfile` vẫn là `backend`. Dòng `FROM runtime AS migration` phải giữ nguyên vì `canMigrate` tìm nó.
- Phiên bản npm được ghim chính xác và có `package-lock.json`.

## Hướng đã cân nhắc

| Hướng | Ưu | Nhược |
|---|---|---|
| **A. Gom hết vào `web/` (người dùng chọn ngày 26/12/2026)** | Một thư mục, một `package.json`; Docker chỉ copy `web/`; giống mọi project Vite | Đổi nhiều đường dẫn trong template, test và tài liệu; backend-only mất SDK |
| B. App trong `web/`, SDK giữ ở `clients/typescript` | Backend-only vẫn sinh được SDK cho bên khác dùng | App vẫn import ra ngoài thư mục của nó; Docker copy hai nơi |
| C. Giữ `web/<framework>`, chỉ chặn chọn hai | Ít sửa nhất | Không giải quyết phần cấu trúc mà người dùng muốn chuẩn hóa |

## Chọn component trong CLI

| Tên | Nội dung |
|---|---|
| `frontend-react` | React |
| `frontend-vue` | Vue |
| `frontend-vanilla` | TypeScript thuần, thay cho tên `frontend` cũ *(đề xuất)* |

**`new` khi chạy tương tác** hỏi hai bước *(đề xuất)*:

```
Select components with ↑/↓, Space to toggle, Enter to confirm.
> [x] rest                      REST API
  [ ] grpc                      gRPC API
  ...

Select a frontend with ↑/↓, Enter to confirm.
> none
  frontend-react                React SPA
  frontend-vue                  Vue SPA
  frontend-vanilla              Vanilla TypeScript SPA
```

- Bước một không còn liệt kê frontend và harness, và được phép để trống.
- Để trống bước một thì bước hai không có `none`, vì project cần ít nhất một thành phần chạy được.
- Chỉ chọn `oauth2` thì vẫn báo lỗi phụ thuộc như hiện nay.

**`add` khi chạy tương tác** chỉ liệt kê phần chưa cài. Project đã có frontend thì không hỏi bước hai và bước một phải chọn ít nhất một mục. Nếu chỉ còn thiếu frontend thì vào thẳng bước hai, không có `none`.

**Không tương tác** (`--components`, tham số của `add`, hoặc nhập qua pipe) giữ một danh sách phân tách bằng dấu phẩy.

**Thông báo lỗi** (nội dung tiếng Anh như các lỗi khác của CLI; câu chữ cụ thể do người làm quyết định):

| Tình huống | Kết quả |
|---|---|
| Danh sách có hai frontend | Lỗi: chỉ chọn một, nêu các tên đã đưa vào. Không tạo gì |
| `add frontend-vue` khi đã có `frontend-react` | Lỗi: project đã có frontend nào. Không ghi gì |
| `add frontend-react` khi đã có chính nó | Như mọi component đã cài: không làm gì |
| Tên `frontend` | Lỗi: nêu ba tên hợp lệ |
| Tên `agent-harness`, `agent-harness-claude-code` | Lỗi: harness có sẵn trong mọi project mới, không cần chọn |

Quy tắc "nhiều nhất một frontend" cũng được kiểm tra khi đọc `.boilerplate.json`, để manifest sửa tay không lách được.

## Agent Harness

- `new` luôn cài kit, với mọi tổ hợp component và cả hai ví dụ. Không có cờ để tắt; ai không cần thì xóa `.claude/` và `CLAUDE.md`.
- Harness không còn là component: không có trong `list`, menu, `components` của manifest hay dòng `Created ... with ...`.
- `add` và `update` không đụng tới file của kit.
- Giữ lệnh `update` *(đề xuất)*, dù hiện nó chỉ thêm Swagger UI cho project REST cũ. Bỏ lệnh này là việc riêng, ngoài phạm vi đợt này.
- Vì kit chỉ được ghi vào project mới, xóa phần gộp `.claude/settings.json`, phần giữ `CLAUDE.md` có sẵn, dòng nhắc import, xử lý `agent-harness-codex` và các test tương ứng *(đề xuất)*.
- Mục README "Update a project created before this layout" được thay bằng một đoạn ngắn: muốn lấy kit mới thì tạo project tạm bằng CLI mới rồi chép `.claude/` sang *(đề xuất)*.

## Manifest

`.boilerplate.json` dùng `version: 3` cho cả hai ví dụ *(đề xuất)*. CLI mới gặp version 1 hoặc 2 thì dừng với lỗi nói rõ project được tạo bằng phiên bản cũ và phải dùng CLI v0.2.0. Như vậy `add` không trộn cấu trúc mới vào project cũ. `components` ghi tên người dùng chọn, ví dụ `["rest", "frontend-react"]`.

## Cấu trúc `web/`

```
web/
  package.json            dev, build, test, lint
  package-lock.json
  index.html
  vite.config.ts          plugin của framework, proxy dev, cấu hình Vitest
  tsconfig.json
  eslint.config.mjs
  openapi-ts.config.mjs   chỉ khi có rest
  src/
    main.tsx              main.ts với Vue và TypeScript thuần
    main.test.ts
    api/                  nơi duy nhất được gọi mạng
      config.ts           cấu hình client protojson, chỉ khi có rest
      generated/          SDK do `make client-ts` sinh, được commit
```

Ví dụ Order thêm vào cấu trúc trên:

```
  src/
    api/orders.ts         thay web/orders.ts
    lib/order-view.ts     thay web/order-view.ts
    pages/                các trang Order của framework đã chọn
    order.css
```

**Lệnh npm**

| Lệnh | Việc |
|---|---|
| `npm run dev` | Vite dev server ở cổng mặc định 5173, chuyển `/v1` tới `FRONTEND_API`, mặc định `http://127.0.0.1:8000` |
| `npm run build` | Kiểm tra kiểu rồi build ra `web/dist` |
| `npm test` | Vitest với jsdom |
| `npm run lint` | ESLint, không cho cảnh báo |

**Dependency**
- ESLint và parser nằm trong `devDependencies` của app. Chỉ project Vue có `vue-eslint-parser`.
- React thêm `@vitejs/plugin-react` để có Fast Refresh *(đề xuất)*. Người làm chọn bản tương thích với Vite đang ghim.
- `@hey-api/openapi-ts` thành `devDependency` ở đúng bản đang dùng, 0.99.0, thay cho `npx --yes` *(đề xuất)*. Nó có mặt cả khi chưa có `rest`, vì `add rest` không sửa `package.json`.
- `package.json` đặt `name` là `web` ở mọi project *(đề xuất)*. Nhờ đó ví dụ Order dùng chung `package.json` và lock file với skeleton.

**Luật lint** *(đề xuất)*
- Ngoài `src/api/`: cấm `fetch`, `XMLHttpRequest`, `EventSource`, `WebSocket`, cấm các package HTTP như danh sách hiện nay, và cấm import `src/api/generated`.
- Trong `src/api/`: được dùng các API trên và SDK. Người dùng không còn phải sửa cấu hình ESLint trước lần gọi API đầu tiên.
- `noInlineConfig` giữ nguyên. Hai ví dụ dùng cùng một cấu hình.

## SDK TypeScript

- `web/openapi-ts.config.mjs` và `web/src/api/config.ts` chỉ được cài khi project có **cả** `rest` và một frontend, bất kể cái nào được thêm trước. `add` cái thứ hai sẽ thêm hai file này.
- `make client-ts` chỉ tồn tại khi có `web/openapi-ts.config.mjs`. Lệnh chạy `make api`, rồi sinh từ `openapi.yaml` ở gốc project ra `web/src/api/generated`.
- `config.ts` nằm trong phạm vi kiểm tra kiểu của app, trong khi `generated/` chưa tồn tại ở project mới. Vì vậy `config.ts` không được import từ `generated/`. Nó phải biên dịch được cả trước và sau lần sinh đầu tiên.
- Ví dụ Order có frontend thì luôn có sẵn `src/api/generated` và `src/api/config.ts`, kể cả khi thiếu `rest`, vì các trang Order cần chúng. File `openapi-ts.config.mjs` vẫn theo quy tắc trên: `add rest` vào project như vậy chỉ thêm file này và giữ nguyên `config.ts` cùng SDK đang có.
- `clients/` bị xóa khỏi template.

## Chạy, build và Compose

Framework chỉ ảnh hưởng tới nội dung `web/`. Mọi thứ bên ngoài dùng một tên `frontend` *(đề xuất)*:

| Phần | Giá trị |
|---|---|
| Mode | `server frontend`, file `cmd/server/frontend_mode.go`, phục vụ `web/dist` |
| Docker | stage `frontend-build` copy `web/`; target `frontend` |
| Compose | service `frontend`, `127.0.0.1:${<PREFIX>_FRONTEND_PORT:-3000}:3000` |
| Biến địa chỉ API | `FRONTEND_API` ở cả hai ví dụ, thay `FRONTEND_ORDER_API` |
| Make | `make frontend` (cài và build), `make test-frontend`, `make lint-frontend`, `make client-ts` |

- `defaultMode` trong `cmd/server/defaults.go` ghi `frontend` khi frontend là component chạy được duy nhất.
- `Dockerfile` ở mọi project, kể cả backend-only, đều có hai stage frontend *(đề xuất)*. BuildKit bỏ qua stage không dùng, và nhờ đó `add frontend-*` không phải sửa `Dockerfile` của người dùng. Tương tự, Make target và job GitLab `frontend-check` chỉ hoạt động khi có `web/package.json`.
- `frontend-check` chạy lint, test và build trong `web/`.
- `.github/workflows/frontend-contract.yml` của ví dụ Order đổi sang đường dẫn mới và giữ bước kiểm tra SDK khi có `rest`.
- `.gitignore`, `.dockerignore` và phần loại trừ trong `.go-arch-lint.yml` đổi sang `web/node_modules` và `web/dist`.

## Nguồn template

Ba framework cùng render ra `web/`, nên không thể đều nằm trong `scaffold/base/web/`. Bố cục *(đề xuất)*:

```
scaffold/base/web/                      phần giống nhau của cả ba
scaffold/frontend/<react|vue|vanilla>/  phần riêng, gốc ứng với web/
scaffold/examples/order/web/            phần Order giống nhau: src/api, src/lib, order.css
scaffold/examples/order/frontend/<react|vue|vanilla>/
                                        trang Order của từng framework
```

- Thứ tự ghép: base, framework, Order chung, Order theo framework. File ở lớp sau thay file cùng đường dẫn ở lớp trước.
- Chỉ framework được chọn mới được đọc.
- `package.json` và `package-lock.json` là file đầy đủ của từng framework; CLI không ghép JSON.
- `TestRootTreeHasNoOrder` và `TestRootTreeHasNoTodo` quét thêm `scaffold/frontend`.
- Bản chép trong overlay mà sau thay đổi này giống hệt base thì xóa.
- Xóa `list-page.ts` của ví dụ Order *(đề xuất)*. File này chỉ để nhận adapter của project cũ; bỏ phần đó thì các trang gọi thẳng `src/api/orders.ts`.

## Test đi kèm project

- `pagination.test.mjs` và `order-view.test.mjs` chuyển thành test Vitest cạnh file nguồn, giữ các trường hợp đang kiểm tra, trừ trường hợp adapter trả về mảng của project cũ. Test cần SDK nằm trong `src/api/` để không vi phạm luật lint.
- `eslint.test.mjs` không còn đi kèm project *(đề xuất)*. Các trường hợp của nó chuyển sang test Go của repo này: chạy `npm run lint` trên project có file vi phạm và kiểm tra đúng luật bị báo, cho cả ba framework.

## Harness và tài liệu

- `frontend-change`, `shadcn.md`, `project.md`, `testing.md`, `add-a-resource.md`, `review-criteria.md`, các skill và agent khác: đổi sang `web/`, `web/src/api/` và lệnh mới.
- Nội dung kit giống nhau ở mọi project. Agent biết framework từ danh sách component mà hook SessionStart đọc trong `.boilerplate.json`.
- `shadcn.md`: React đã có `vite.config.ts`, nên bước tạo file này đổi thành sửa file có sẵn. Kiểm tra lại các lệnh `init` với cấu trúc mới. TypeScript thuần vẫn không dùng được shadcn.
- Cập nhật `README.md`, `docs/cli.md`, `CLAUDE.md`, README của skeleton và của Order. `docs/cli.md` nói rõ: mỗi project một frontend, không đổi framework bằng CLI, project cũ không được hỗ trợ.

## Kiểm chứng

**Go test**
- Chọn hai frontend, thêm frontend thứ hai, tên `frontend` và tên harness đều báo lỗi và không ghi gì.
- Luồng tương tác của `new` và `add`, gồm các trường hợp để trống bước một.
- Manifest version 1 và 2 bị từ chối.
- Mọi project mới có đủ kit; `add` không đổi file của kit.
- `rest` trước rồi frontend, và ngược lại, cho cùng bộ file như khi `new` với cả hai.
- Project của một framework không chứa file hay dependency riêng của framework khác.
- Backend-only không có `web/`, `clients/` hay target `client-ts`.

**Với từng framework** (cần mạng)
- Skeleton: `npm ci`, lint, test, build khi chưa có proto. Với một proto mẫu: `make client-ts` rồi build lại.
- Order: lint, test, build và SDK không lệch.

**CI**
- `make test-skeleton` và `make example-order` nhận biến `FRONTEND`, mặc định `react`.
- Phần Go chạy một lần. Phần frontend chạy theo ma trận `react`, `vue`, `vanilla`.
- `make skeleton-generated` chỉ cần một frontend.

**Chạy thật, một lần trước khi kết thúc**
- `make smoke-boilerplate` với React và Vue.
- Với React: chạy `rest`, chạy `npm run dev`, mở trang Order trong trình duyệt và tạo một đơn hàng qua proxy.

## Để người làm quyết định

- Tên hàm, cách tổ chức `catalog` và cách ánh xạ thư mục framework sang `web/`.
- Cách để luật ESLint chung không bị chép lệch giữa bản có và không có Vue parser.
- Cách viết kiểu cho `config.ts`, miễn đạt yêu cầu ở mục SDK.
- Cách chia commit và thứ tự thực hiện, miễn mỗi commit qua được `go test ./...`.
