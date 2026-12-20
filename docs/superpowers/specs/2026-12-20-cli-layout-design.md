# Bố cục mã CLI — thiết kế ngắn

**Ngày:** 20/12/2026. **Trạng thái:** chờ người dùng duyệt.

## Mục đích
Gốc repo còn 22 file `.go` của CLI (khoảng 6.600 dòng gồm test) nằm chung một package `main`. Người dùng thấy rối và muốn đưa chúng ra khỏi gốc. `main.go` giữ ở gốc để `go install github.com/viktorngo/go-fullstack@latest` không đổi (quyết định của người dùng, 20/12/2026).

## Mục tiêu / không mục tiêu
- Mục tiêu: gốc chỉ còn `main.go`, `go.mod`, `go.sum`, `Makefile`, tài liệu, và các thư mục `internal/`, `scaffold/`, `docs/`, `scripts/`, `demos/`, `evals/`.
- Mục tiêu: hành vi CLI và đầu ra của dự án sinh ra không đổi, kiểm bằng so sánh từng byte với CLI ở HEAD hiện tại.
- Không mục tiêu: đổi tên lệnh, đổi nội dung `scaffold/`, tách thêm package nhỏ hơn mức cần.

## Hướng đã cân nhắc
1. **Một package `internal/generator` chứa cả lệnh lẫn engine.** Dễ nhất, nhưng `main.go` thành vỏ rỗng và package vẫn lớn.
2. **Hai package: `internal/cli` (phân tích lệnh, hỏi đáp tương tác) và `internal/project` (render, update, lock, transaction, oauth2, compose, swagger).** Chọn hướng này. Mã hiện dùng chung nhiều kiểu (`rewrite`, `*os.Root`), nên engine ở lại một package thay vì chia nhỏ hơn.
3. Chia engine thành nhiều package (`compose`, `swagger`, ...). Bỏ qua: phải xuất nhiều tên và tạo phụ thuộc vòng, lợi ích nhỏ.

## Bố cục đích
```
main.go                       gọi cli.Run; chứa //go:embed go.mod go.sum
internal/cli/                 từ main.go: usage, run, prompt, flag
internal/project/             scaffold.go, project*.go, compose.go, update_swagger_config.go
scaffold/embed.go             package scaffold, //go:embed base, examples, agent-harness
scaffold/{base,examples,agent-harness}
internal/tools/tools.go       từ tools.go (build tag tools, giữ pin go.mod)
```
Test đi theo mã của nó. Test cần đường dẫn gốc repo (`skeleton_*_test`, `smoke_*_test`, `source_mcp_test`) tìm gốc bằng cách đi lên đến `go.mod`.

## Ràng buộc
- `go:embed` không đọc được `..`: `go.mod`/`go.sum` phải được nhúng từ `main.go` ở gốc rồi truyền xuống `project` (pinnedMod); phần `scaffold/` nhúng từ package `scaffold`.
- Makefile, CI, `scripts/`, tài liệu hiện gọi `go run .`/`go build .`: vẫn đúng vì `main.go` ở gốc. Chỉ đổi các chỗ trỏ tới file Go đã chuyển.
- Đầu ra dự án sinh ra giống từng byte bản trước (none, todo 9 component, rest-only, module template).
- Không push.

## Để người xây quyết
Tên hàm xuất ra giữa `cli` và `project`; cách `scripts/` dùng lại engine (hiện gọi CLI qua `go run`).
