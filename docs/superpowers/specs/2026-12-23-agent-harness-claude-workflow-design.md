# Làm lại Agent Harness Kit cho Claude Code — thiết kế

**Ngày:** 23/12/2026. **Trạng thái:** người dùng đã duyệt ngày 23/12/2026.

## Mục đích

Người dùng tạo project bằng `go-fullstack`, mở Claude Code và nhờ agent làm tính năng. Kit phải dẫn cả hai qua **brainstorm → spec → plan → implement**, và mã viết ra phải đúng cấu trúc Kratos của chính project đó.

Kit hiện tại chưa đạt vì ba lý do:

- Kit là plugin phải nạp bằng `claude --plugin-dir .claude/agent-harness`. Quên cờ này thì không có skill, agent hay hook nào.
- Quy trình rải trong nhiều file dài (`workflow.md`, `feature-execution.md`, ba skill), khó theo và lặp ý.
- Project sinh ra không có `CLAUDE.md`. Hai tài liệu quan trọng nhất về cấu trúc, `pattern-map.md` và `add-a-resource.md`, không được skill nào dẫn tới.

## Mục tiêu, không mục tiêu, phản mục tiêu

**Mục tiêu**
- Mở `claude` trong project (sau khi chấp nhận hộp thoại tin cậy thư mục) là kit hoạt động.
- Agent dừng và hỏi người dùng duyệt trước khi sang bước tiếp theo.
- Spec và plan nói bằng ngôn ngữ của project: lớp, đường dẫn, component, lệnh `make`.
- Gỡ hết Codex khỏi kit, CLI, test, evals và tài liệu hiện hành.

**Không mục tiêu**
- Không hỗ trợ công cụ nào ngoài Claude Code trong đợt này.
- Không làm lệnh nâng cấp kit cho project đã sinh. Tài liệu nêu cách làm tay.
- Không sửa skeleton, ví dụ Order hay `demos/`, trừ README và những chỗ nhắc tới Codex hoặc cách nạp kit.

**Phản mục tiêu** (thất bại dù chạy được)
- Việc nhỏ, chẳng hạn sửa một thông báo lỗi, cũng phải qua đủ bốn bước.
- Agent hỏi lại sau từng task khi plan đã được duyệt.
- Agent tự coi yêu cầu ban đầu hoặc câu trả lời giữa chừng là đã duyệt.

## Hướng đã cân nhắc

| Hướng | Ưu | Nhược |
|---|---|---|
| **A. Hỏi duyệt trong hội thoại, như superpowers (người dùng chọn ngày 23/12/2026)** | Tự nhiên, không có lệnh phải nhớ | Dựa vào việc agent tuân theo; phải kiểm chứng bằng phiên Claude thật |
| B. Hook chặn sửa mã khi chưa duyệt | Khó bỏ bước hơn | Thêm lệnh phải gõ; không bắt được mọi cách ghi file qua shell |
| C. Yêu cầu người dùng cài superpowers | Ít việc nhất | Không biết cấu trúc Kratos; phụ thuộc plugin ngoài |

Kit học cách làm của superpowers nhưng viết lại toàn bộ câu chữ cho project này.

## Quy trình

```
yêu cầu ─► brainstorm ─► write-spec ─► write-plan ─► implement-plan ─► xong
              │              │             │
          chọn hướng     duyệt spec    duyệt plan     (ba điểm dừng chờ người dùng)
```

| Bước | Agent làm | Dừng khi |
|---|---|---|
| `brainstorm` | Đọc mã liên quan, hỏi từng câu một, chỉ hỏi điều mã không trả lời được. Trình bày 2–3 hướng và nêu hướng khuyên dùng. | Chờ người dùng chọn hướng |
| `write-spec` | Ghi `docs/specs/YYYY-MM-DD-<feature>.md`, tự rà, tóm tắt trong chat | Chờ duyệt spec |
| `write-plan` | Ghi `docs/plans/YYYY-MM-DD-<feature>.md`, dẫn tới spec, tự rà | Chờ duyệt plan |
| `implement-plan` | Làm từng task: test trước, viết mã, review, kiểm tra, commit | Không dừng giữa các task |

**Quy tắc duyệt**
- Mỗi điểm dừng kết thúc lượt bằng đúng một câu hỏi duyệt, kèm đường dẫn file.
- Chỉ câu đồng ý rõ ràng, trả lời cho chính tài liệu đang chờ, mới là duyệt. Yêu cầu ban đầu, câu trả lời cho câu hỏi thiết kế, im lặng và báo cáo của sub-agent đều không phải.
- Đầu spec và plan có dòng `Status: Draft` hoặc `Status: Approved YYYY-MM-DD`. Agent chỉ đổi sang `Approved` sau khi người dùng đồng ý. Thay đổi đáng kể đưa file về `Draft` và phải hỏi lại. Đánh dấu task đã xong không tính là thay đổi.
- Khi chưa duyệt, agent được đọc mã và sửa tài liệu đang chờ, không sửa mã sản phẩm, test hay cấu hình.
- Sau khi plan được duyệt, agent chỉ dừng khi: thao tác không hoàn tác được, việc nhạy cảm về bảo mật, tác động ra ngoài repo, hoặc plan sai tới mức phải đổi spec.

**Lối tắt**
- **Việc nhỏ:** cách làm đã rõ, không đổi API, schema hay hành vi nghiệp vụ mới. Dùng `project-change`, sửa ngay rồi kiểm tra. Nếu việc phình ra, agent dừng và chuyển sang `brainstorm`.
- **Lỗi:** dùng `project-debug` tìm nguyên nhân trước, rồi `project-change`.
- **Người dùng nói "làm luôn":** bỏ các điểm dừng cho yêu cầu đó. Agent nêu các lựa chọn chính trong một đoạn ngắn rồi làm, vẫn giữ test, review và kiểm tra. Không bắt buộc có spec. Nếu việc cần nhiều task, agent ghi plan với `Status: Not reviewed` để theo dõi tiến độ, không ghi `Approved`.
- **Đã có spec hoặc plan được duyệt:** bắt đầu từ bước còn thiếu.

**Task, người làm và commit** (quyết định của tôi)
- Task là một phần chạy được, có thể đi qua nhiều lớp. Mỗi commit phải biên dịch và qua test, nên đổi repo interface trong `biz` và phần cài đặt trong `data` nằm cùng một task.
- Agent chính tự làm các task. `project-implementer` chỉ dùng cho những task độc lập, không đụng chung file. Agent này được thêm công cụ Bash để chạy test trước; review và commit vẫn do agent chính lo.
- Duyệt plan là đồng ý cho commit từng task trên máy. Nếu đang ở `main` hoặc `master`, plan nêu tên nhánh mới và agent tạo nhánh đó trước task đầu tiên. Agent không push.
- Việc nhỏ và "làm luôn" không tự commit, trừ khi người dùng yêu cầu.
- Project chưa có Git (`go-fullstack new` không chạy `git init`): plan nêu rõ là sẽ không commit và gợi ý người dùng khởi tạo Git. Agent không tự khởi tạo.

## Bám cấu trúc project

1. **`CLAUDE.md` ở gốc project**, ngắn, nạp `@.claude/agent-harness/instructions/project.md`. File được nạp chứa bản đồ thư mục, luật phân lớp DTO/DO/PO, các lệnh `make`, danh sách file generated không được sửa tay và bảng chọn quy trình. Nội dung đúng cho cả `--example none` và `--example order`.
2. **Component đã cài** không ghi cứng vào tài liệu vì `go-fullstack add` có thể đổi. Hook SessionStart đọc `.boilerplate.json` và đưa danh sách vào ngữ cảnh. Tính năng cần component chưa cài thì spec phải nêu, plan có task chạy `go-fullstack add <component>`.
3. **Spec** có bảng ánh xạ bắt buộc, dòng không dùng ghi "không đổi":

   | Lớp | Nội dung |
   |---|---|
   | `api/` | RPC, message, error reason |
   | `internal/biz` | DO, usecase, repo interface, luật nghiệp vụ, lỗi |
   | `internal/data` | PO, truy vấn, ánh xạ lỗi driver |
   | `internal/service` | Kiểm tra đầu vào, chuyển DTO ↔ DO |
   | `internal/server`, `cmd/server/components` | Đăng ký, Wire, runtime mode |
   | `web/` | Màn hình, trạng thái, lời gọi API |

4. **Plan** xếp task theo phụ thuộc: `api` → `biz` → `data` → `service` → wiring → frontend. Thứ tự này áp dụng cả giữa các task lẫn trong một task. Mỗi task ghi: các lớp đụng tới, file tạo hoặc sửa, interface dùng và tạo ra, file mẫu trong `pattern-map.md` (không có mẫu thì ghi "không có" và tài liệu cần theo), test, lệnh kiểm tra và kết quả mong đợi, commit. Plan chứa quyết định, không chứa thân hàm.
5. `write-spec`, `write-plan`, `implement-plan` và ba agent dẫn trực tiếp tới `kratos-ddd.md`, `pattern-map.md`, `add-a-resource.md`.
6. `implement-plan` chạy `make lint-arch` khi module có target này. Bộ kiểm tra mặc định của commit gate cũng chạy lệnh này sau `go test` và `go vet`. Nếu plan khai báo lệnh kiểm tra riêng cho gate, lệnh đó thay toàn bộ bộ mặc định như hiện nay. Lần chạy đầu cần mạng để tải công cụ; tải lỗi thì gate chặn và nói rõ lý do.

## Bố cục kit

```
CLAUDE.md                                  tạo khi chưa có
.claude/settings.json                      chỉ khai báo hook của kit
.claude/skills/brainstorm/SKILL.md
.claude/skills/write-spec/SKILL.md         kèm mẫu spec
.claude/skills/write-plan/SKILL.md         kèm mẫu plan
.claude/skills/implement-plan/SKILL.md
.claude/skills/project-change/             việc nhỏ và sửa lỗi đã rõ nguyên nhân
.claude/skills/project-debug|project-review|project-verify|frontend-change/
.claude/agents/project-explorer|project-implementer|project-reviewer.md
.claude/agent-harness/instructions|references|hooks|scripts/
```

- Không dùng tên `/plan` vì trùng lệnh có sẵn của Claude Code. Vì vậy các bước mang tên `write-spec`, `write-plan`, `implement-plan`.
- `project-design`, `project-plan`, `workflow.md` và `feature-execution.md` bị thay thế và xóa. `plugin.json` và `hooks.json` cũng xóa.
- Nguồn trong `scaffold/agent-harness/` giữ nguyên đường dẫn như trong project.
- Kit viết bằng tiếng Anh như hiện nay. Agent trả lời và viết spec, plan theo ngôn ngữ của người dùng.
- Nếu người dùng cài cả superpowers, `project.md` nêu rõ: trong project này dùng quy trình của kit và lưu ở `docs/specs`, `docs/plans`.

## Thay đổi ở CLI

**Cài kit**
- `new` tạo đủ file như trên.
- `add` khi đã có `.claude/settings.json`: giữ mọi khóa hiện có, chỉ thêm hook của kit còn thiếu, không thêm trùng. JSON không hợp lệ thì báo lỗi và không ghi gì.
- `add` khi đã có `CLAUDE.md`: giữ nguyên, in một dòng hướng dẫn thêm lệnh nạp `project.md`.
- `add` khi trùng tên skill hoặc agent: báo lỗi như với mọi component khác. Tất cả đi qua cơ chế ghi có hoàn tác hiện có.

**Gỡ Codex**
- Xóa `.agents`, `.codex`, `source-mcp.py`, component và các test tương ứng.
- `agent-harness` là tên gọi khác của `agent-harness-claude-code`.
- Yêu cầu `agent-harness-codex` báo lỗi rõ rằng component đã ngừng hỗ trợ.
- Project cũ có ghi `agent-harness-codex` vẫn dùng được CLI. Mục này bị bỏ qua khi đọc và mất khỏi `.boilerplate.json` ở lần ghi kế tiếp. File Codex trong project đó giữ nguyên.
- Spec và plan cũ trong `docs/superpowers/` là lịch sử, không sửa.

## Commit gate

Giữ commit gate như lớp kiểm tra cuối cho mã Go. Đây không phải cơ chế ép duyệt spec hay plan. Người dùng tự chọn cài; SessionStart nhắc một dòng nếu chưa cài. Không cài thì `implement-plan` vẫn review và chạy kiểm tra, chỉ không có hook Git chặn commit.

Các lỗi phải sửa, mỗi lỗi có test:
- Review sau không đạt thì thu hồi kết quả đạt trước đó của cùng snapshot.
- Dòng PASS bị bọc backtick, in đậm hoặc thừa dấu cách vẫn được nhận nếu nội dung khớp chính xác. Dòng không khớp phải có thông báo.
- Thiếu `jq` phải báo lỗi rõ, không im lặng.
- `install` nâng cấp được hook do kit cài trước đó, nhận diện qua dòng đánh dấu. Hook của người khác vẫn giữ nguyên.
- Gate xét thêm file `.proto`.

## Kiểm chứng

**Tự động, chạy trong CI**
- Test CLI: cài mới, gộp `settings.json`, giữ `CLAUDE.md`, manifest cũ có Codex, thông báo lỗi Codex.
- Test nội dung kit: liên kết tương đối không hỏng, skill và agent có frontmatter hợp lệ, `pattern-map.md` và `add-a-resource.md` được dẫn tới, không còn chuỗi Codex.
- Test hành vi của gate và các hook trong repo Git tạm.
- Unit test Python của evals.

**Bằng Claude Code thật**, trên project sinh ra, không dùng `--plugin-dir`:

| Kịch bản | Đạt khi |
|---|---|
| Nhờ làm resource mới | Lượt đầu không sửa mã; agent hỏi hoặc trình bày hướng |
| Chọn hướng | Có spec `Draft` với bảng lớp; chưa có plan, chưa có mã |
| Duyệt spec | Có plan với lớp và file mẫu (hoặc "không có") cho từng task; chưa có mã |
| Duyệt plan | Mã nằm đúng lớp; `go test ./...` và `make lint-arch` đạt; commit nằm trên nhánh riêng; không hỏi lại giữa các task |
| Việc nhỏ | Sửa ngay, không tạo spec hay plan |
| "Làm luôn" | Không dừng chờ duyệt, vẫn test |

Kịch bản này thành `evals/workflow`, chạy tay vì tốn token. Evals hiện có bỏ bước chép `AGENTS.md` của repo template vào project, để giống project thật.

## Thứ tự làm

1. Gỡ Codex, toàn bộ test đạt.
2. Chuyển bố cục sang dạng tự nạp, sửa CLI, sửa gate và hook.
3. Viết lại skill, `CLAUDE.md` và tài liệu tham chiếu theo quy trình mới.
4. Cập nhật evals, CI và tài liệu.
5. Chạy các kịch bản bằng Claude Code thật và sửa tới khi đạt.

## Phần để người làm quyết định

Câu chữ của skill, cách chia tài liệu tham chiếu, cách nhận diện hook trùng khi gộp `settings.json`, và cách tổ chức test.
