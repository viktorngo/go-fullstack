"""Source anchors and questions for the Order navigation evals."""

from dataclasses import dataclass

BIZ_ORDER = "internal/biz/order.go"
BIZ_EVENT = "internal/biz/order_event.go"
DATA_EVENT = "internal/data/order_event.go"
DATA_WORKFLOW = "internal/data/order_workflow.go"
SERVICE_ORDER = "internal/service/order.go"
SERVICE_EVENT = "internal/service/order_event.go"
SERVER_KAFKA = "internal/server/kafka.go"


@dataclass(frozen=True)
class Case:
    question: str
    symbols: dict
    relations: dict
    reference_targets: tuple
    summary_patterns: tuple


CASES = {
    "cancel-signal": Case(
        question=(
            "Start at service.OrderService.CancelOrder in internal/service/order.go. Follow its "
            "call into the order usecase, the usecase's transactional helper that stores the new "
            "status, the workflow signaler port it calls after that, and the concrete Temporal "
            "implementation of that port method. Report the five declarations on this path, three "
            "direct call sites, and one implementation relation. Explain when the cancellation is "
            "signalled relative to the transaction, which cancellations are signalled, and what "
            "happens when the signal fails. Query references for the exact usecase Cancel method. "
            "Scope the answer to internal/service/order.go, internal/biz/order.go, "
            "internal/biz/order_event.go and internal/data/order_workflow.go."
        ),
        symbols={
            "service.OrderService.CancelOrder": (SERVICE_ORDER, "func (s *OrderService) CancelOrder("),
            "biz.OrderUsecase.Cancel": (BIZ_ORDER, "func (uc *OrderUsecase) Cancel("),
            "biz.OrderUsecase.change": (BIZ_ORDER, "func (uc *OrderUsecase) change("),
            "biz.OrderWorkflowSignaler.SignalOrderCancelled": (BIZ_EVENT, "SignalOrderCancelled(ctx context.Context, orderID uuid.UUID) error"),
            "data.orderWorkflowSignaler.SignalOrderCancelled": (DATA_WORKFLOW, "func (s *orderWorkflowSignaler) SignalOrderCancelled("),
        },
        relations={
            ("call", "service.OrderService.CancelOrder", "biz.OrderUsecase.Cancel"):
                (SERVICE_ORDER, "s.uc.Cancel(ctx, order.ID, biz.CancelReasonCustomer)"),
            ("call", "biz.OrderUsecase.Cancel", "biz.OrderUsecase.change"):
                (BIZ_ORDER, "order, err := uc.change(ctx, id, OrderStatusCancelled,"),
            ("call", "biz.OrderUsecase.Cancel", "biz.OrderWorkflowSignaler.SignalOrderCancelled"):
                (BIZ_ORDER, "uc.signaler.SignalOrderCancelled(ctx, order.ID)"),
            ("implementation", "data.orderWorkflowSignaler.SignalOrderCancelled", "biz.OrderWorkflowSignaler.SignalOrderCancelled"):
                (DATA_WORKFLOW, "func (s *orderWorkflowSignaler) SignalOrderCancelled("),
        },
        reference_targets=("biz.OrderUsecase.Cancel",),
        summary_patterns=(r"after (?:the )?(?:transaction|commit)|commit", r"customer", r"best.?effort|log"),
    ),
    "consumer-workflow": Case(
        question=(
            "Start at the order events Kafka topic registration in internal/server/kafka.go. "
            "Identify the function that registers it, the registered service handler, its business "
            "usecase method, and the workflow starter's port and concrete method. Report those five "
            "declarations, the registration, both calls between those layers, and the starter "
            "implementation relation. Explain which events start a workflow and why a redelivered "
            "event does not start a second one. Query references for the exact business "
            "HandleOrderEvent method. Scope the answer to internal/server/kafka.go, "
            "internal/{service,biz}/order_event.go, and internal/data/order_workflow.go."
        ),
        symbols={
            "server.NewKafkaServer": (SERVER_KAFKA, "func NewKafkaServer("),
            "service.OrderEventHandler.HandleOrderEvent": (SERVICE_EVENT, "func (h *OrderEventHandler) HandleOrderEvent("),
            "biz.OrderEventUsecase.HandleOrderEvent": (BIZ_EVENT, "func (uc *OrderEventUsecase) HandleOrderEvent("),
            "biz.OrderWorkflowStarter.StartOrderFulfillment": (BIZ_EVENT, "StartOrderFulfillment(ctx context.Context, orderID uuid.UUID) (running bool, err error)"),
            "data.orderWorkflowStarter.StartOrderFulfillment": (DATA_WORKFLOW, "func (s *orderWorkflowStarter) StartOrderFulfillment("),
        },
        relations={
            ("registration", "server.NewKafkaServer", "service.OrderEventHandler.HandleOrderEvent"):
                (SERVER_KAFKA, "srv.Handle(kc.GetOrderEventsTopic(), orderEvents.HandleOrderEvent)"),
            ("call", "service.OrderEventHandler.HandleOrderEvent", "biz.OrderEventUsecase.HandleOrderEvent"):
                (SERVICE_EVENT, "h.uc.HandleOrderEvent(ctx, event)"),
            ("call", "biz.OrderEventUsecase.HandleOrderEvent", "biz.OrderWorkflowStarter.StartOrderFulfillment"):
                (BIZ_EVENT, "uc.starter.StartOrderFulfillment(ctx, event.OrderID)"),
            ("implementation", "data.orderWorkflowStarter.StartOrderFulfillment", "biz.OrderWorkflowStarter.StartOrderFulfillment"):
                (DATA_WORKFLOW, "func (s *orderWorkflowStarter) StartOrderFulfillment("),
        },
        reference_targets=("biz.OrderEventUsecase.HandleOrderEvent",),
        summary_patterns=(r"placed", r"order id|workflow id|already.?started|duplicate|idempot|use.?existing"),
    ),
    "outbox-dispatch": Case(
        question=(
            "Disambiguate the two PublishOrderEvent declarations in internal/biz/order_event.go and "
            "internal/data/order_event.go. Find the production caller in internal/biz/order.go and "
            "every production method in that same file that directly calls that caller. Report five "
            "declarations, the actual call sites, and the implementation relation. Inspect whether "
            "the publish call dispatches through the interface or a concrete receiver and explain "
            "what happens relative to commit. Query references for both PublishOrderEvent declarations "
            "and classify the call using the type at the call site. Limit the answer to the three "
            "listed files."
        ),
        symbols={
            "biz.OrderEventPublisher.PublishOrderEvent": (BIZ_EVENT, "PublishOrderEvent(context.Context, *OrderEvent) error"),
            "data.orderEventPublisher.PublishOrderEvent": (DATA_EVENT, "func (orderEventPublisher) PublishOrderEvent("),
            "biz.OrderUsecase.publish": (BIZ_ORDER, "func (uc *OrderUsecase) publish("),
            "biz.OrderUsecase.place": (BIZ_ORDER, "func (uc *OrderUsecase) place("),
            "biz.OrderUsecase.change": (BIZ_ORDER, "func (uc *OrderUsecase) change("),
        },
        relations={
            ("call", "biz.OrderUsecase.place", "biz.OrderUsecase.publish"):
                (BIZ_ORDER, "return uc.publish(ctx, OrderEventPlaced, created)"),
            ("call", "biz.OrderUsecase.change", "biz.OrderUsecase.publish"):
                (BIZ_ORDER, "return uc.publish(ctx, orderEventTypes[target], changed)"),
            ("call", "biz.OrderUsecase.publish", "biz.OrderEventPublisher.PublishOrderEvent"):
                (BIZ_ORDER, "uc.events.PublishOrderEvent(ctx,"),
            ("implementation", "data.orderEventPublisher.PublishOrderEvent", "biz.OrderEventPublisher.PublishOrderEvent"):
                (DATA_EVENT, "func (orderEventPublisher) PublishOrderEvent("),
        },
        reference_targets=("biz.OrderEventPublisher.PublishOrderEvent", "data.orderEventPublisher.PublishOrderEvent"),
        summary_patterns=(r"interface|port|dynamic", r"before (?:the )?(?:transaction )?(?:tx\.)?commit|same transaction|in(?:side)? (?:the|one) transaction|outbox"),
    ),
}
