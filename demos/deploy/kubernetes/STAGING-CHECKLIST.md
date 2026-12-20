# Checklist bàn giao DevOps — Todo Service staging

> Tạm ngưng: checklist này vẫn mô tả ví dụ Todo đã bị gỡ và chưa được cập nhật theo API Order. Smoke test `SyncTodos` và gRPC probe của `verify-rollout.sh` đã bị xóa cùng mã Todo, nên script dừng kèm thông báo. Xem [Dormant demo entry points](../../../README.md#dormant-demo-entry-points).

**Mục tiêu:** Dựng staging, nghiệm thu `SyncTodos` qua Ingress thật, diễn tập rollback và xác nhận alert đến đúng người trực trước khi mở production canary.

## 1. DevOps — Dựng staging

- [ ] Chốt Kubernetes context, namespace, hostname gRPC staging và registry. Ghi lại hai image digest `BASE_IMAGE` và `NEXT_IMAGE` để diễn tập nâng cấp và rollback.
- [ ] Chuẩn bị database MySQL 8.4, Kafka topic chính và `.dlq`, Temporal namespace/task queue riêng. Tạo `todo-dependencies`, `todo-app-db` và `todo-migration-db`. Với DB đã có dữ liệu, đối chiếu schema để chọn baseline trước lần deploy Atlas đầu tiên. [Cấu hình Kubernetes](README.md)
- [ ] Cấu hình DNS và TLS trên Ingress. Client kết nối bằng gRPC qua TLS/HTTP2, Ingress chuyển tiếp gRPC plaintext tới `todo-api:9000`. Nếu dùng AWS ALB, tạo Service và Ingress trước khi deploy pod để controller gắn readiness gate. [ALB pod readiness gate](https://kubernetes-sigs.github.io/aws-load-balancer-controller/latest/deploy/pod_readiness_gate/)
- [ ] Nối OTLP tới Collector, nạp rule vào Prometheus và cấu hình Alertmanager gửi tới receiver staging đã thống nhất. Xác minh metric mang đúng nhãn cluster/namespace và worker có quyền đọc offset của Kafka consumer group. [Prometheus rules](../observability/alerts.yaml)

## 2. Team app — Chuẩn bị bản bàn giao

- [ ] Bàn giao commit, hai image digest có lệnh `migrate`, cùng kết quả test của bản candidate. Xác nhận image nền vẫn đọc được schema sau migration và xử lý được event, workflow đang tồn tại sau khi candidate chạy.
- [ ] Chốt cùng DevOps chính sách truy cập HTTP/gRPC và điểm thực thi xác thực. Nếu Kafka yêu cầu SASL/TLS hoặc Temporal yêu cầu mTLS/API key, team app bổ sung cấu hình client tương ứng trước khi nghiệm thu.
- [ ] Chuẩn bị Todo thử nghiệm và đặt `KRATOS_TODO_REMINDER_DELAY` ngắn trên staging để quan sát workflow hoàn tất. Giữ Todo này đến khi activity chạy xong, rồi dọn dữ liệu thử. (smoke test `SyncTodos` đã bị xóa cùng ví dụ Todo)

## 3. DevOps + team app — Nghiệm thu `SyncTodos` và rollback

Chạy từ repo root, trên máy truy cập được Ingress staging. `GRPC_HOST` là hostname, có thể kèm port.

```bash
bash demos/deploy/kubernetes/deploy.sh \
  "$KCTX" "$NS" "$BASE_IMAGE"

bash demos/deploy/kubernetes/verify-rollout.sh \
  "$KCTX" "$NS" "$NEXT_IMAGE" "$GRPC_HOST"

# Diễn tập rollback có tải sau khi candidate đã ổn định.
bash demos/deploy/kubernetes/verify-rollout.sh \
  "$KCTX" "$NS" "$BASE_IMAGE" "$GRPC_HOST"
```

- [ ] **Rollout pass** khi migration Job hoàn tất, cả API và worker đạt `2/2` Ready, và mỗi probe `SyncTodos` trước, trong, sau khi thay pod nhận đúng hai phản hồi ghi rồi đóng stream sạch. Script mở stream mới ở mỗi lần probe. [Rollout verifier](verify-rollout.sh)
- [ ] **Luồng dữ liệu pass** khi một Todo tạo qua Ingress có trace nối từ `SyncTodos` tới Kafka và Temporal, bản ghi outbox được xử lý hết và workflow `todo-reminder-<todo_id>` hoàn tất activity.
- [ ] **Rollback pass** khi cả hai Deployment trở về đúng digest nền, `SyncTodos` tiếp tục pass và worker xử lý được dữ liệu còn chờ. Nếu candidate lỗi đến mức verifier không qua preflight, dùng `deploy.sh "$KCTX" "$NS" "$BASE_IMAGE"` để khôi phục workload, rồi kiểm tra lại readiness và Ingress. Giữ schema tương thích đã áp dụng. [Script deploy](deploy.sh)

## 4. DevOps + on-call — Nghiệm thu alert

- [ ] Chạy `promtool test rules demos/deploy/observability/alerts.test.yaml`. Trên staging, tạo tình huống có kiểm soát cho từng rule và xác nhận cả trạng thái `firing` trong Prometheus lẫn thông báo thực tế ở receiver. [Prometheus rule tests](https://prometheus.io/docs/prometheus/latest/configuration/unit_testing_rules/) · [Alertmanager](https://prometheus.io/docs/alerting/latest/alertmanager/)
  - **Kafka lag:** Tạo backlog trên topic staging, giữ worker xuất metric và xác nhận `TodoKafkaConsumerLagHigh` khi lag vượt **1.000 offsets trong 5 phút**. Dừng tải và kiểm tra lag giảm, alert hết firing.
  - **DLQ:** Gửi một event thử đã đánh dấu với payload sai định dạng vào topic staging. Xác nhận worker ghi đúng record vào `.dlq` và `TodoKafkaDLQPublished` firing trong cửa sổ **10 phút** kể từ lần ghi.
  - **Outbox:** Tạm dừng worker trong cửa sổ test, giữ API chạy và tạo Todo qua Ingress. Xác nhận `TodoOutboxOldestPendingHigh` khi bản ghi chờ **trên 300 giây liên tục trong 5 phút**. Khôi phục worker, kiểm tra hàng đợi được xử lý và alert hết firing.
- [ ] Lưu bằng chứng vào ticket bàn giao gồm hai digest, log rollout/rollback, Todo ID, trace ID và thông báo alert. **DevOps và team app cùng xác nhận các mục trên đạt trước khi mở canary.**
