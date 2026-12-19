"""Source anchors and questions for the Todo navigation evals."""

from dataclasses import dataclass

BIZ_TODO = "internal/biz/todo.go"
BIZ_EVENT = "internal/biz/todo_event.go"
DATA_TODO = "internal/data/todo.go"
DATA_EVENT = "internal/data/todo_event.go"
DATA_REMINDER = "internal/data/todo_reminder.go"
SERVICE_TODO = "internal/service/todo.go"
SERVICE_EVENT = "internal/service/todo_event.go"
SERVER_KAFKA = "internal/server/kafka.go"


@dataclass(frozen=True)
class Case:
    question: str
    symbols: dict
    relations: dict
    reference_targets: tuple
    summary_patterns: tuple


CASES = {
    "partial-update": Case(
        question=(
            "Start at service.TodoService.UpdateTodo in internal/service/todo.go. Find its only "
            "direct caller in that production file. Follow the handler's UpdateTodo call through "
            "the usecase, repository port, and concrete storage implementation. Report the five "
            "declarations on this path, three direct call sites, and one implementation relation. "
            "Explain what the service does with the field mask and which layer applies the selected "
            "fields to storage. Query references for the exact usecase UpdateTodo method. "
            "Scope the answer to internal/{service,biz,data}/todo.go."
        ),
        symbols={
            "service.TodoService.SyncTodos": (SERVICE_TODO, "func (s *TodoService) SyncTodos("),
            "service.TodoService.UpdateTodo": (SERVICE_TODO, "func (s *TodoService) UpdateTodo("),
            "biz.TodoUsecase.UpdateTodo": (BIZ_TODO, "func (uc *TodoUsecase) UpdateTodo("),
            "biz.TodoRepo.UpdateTodo": (BIZ_TODO, "UpdateTodo(context.Context, *Todo, TodoUpdateFields)"),
            "data.todoRepo.UpdateTodo": (DATA_TODO, "func (r *todoRepo) UpdateTodo("),
        },
        relations={
            ("call", "service.TodoService.SyncTodos", "service.TodoService.UpdateTodo"):
                (SERVICE_TODO, "s.UpdateTodo(stream.Context()"),
            ("call", "service.TodoService.UpdateTodo", "biz.TodoUsecase.UpdateTodo"):
                (SERVICE_TODO, "s.uc.UpdateTodo(ctx,"),
            ("call", "biz.TodoUsecase.UpdateTodo", "biz.TodoRepo.UpdateTodo"):
                (BIZ_TODO, "uc.repo.UpdateTodo(ctx,"),
            ("implementation", "data.todoRepo.UpdateTodo", "biz.TodoRepo.UpdateTodo"):
                (DATA_TODO, "func (r *todoRepo) UpdateTodo("),
        },
        reference_targets=("biz.TodoUsecase.UpdateTodo",),
        summary_patterns=(r"field.?mask|update.?mask", r"service", r"storage|internal/data|\bdata\b|repo"),
    ),
    "consumer-reminder": Case(
        question=(
            "Start at the Todo Kafka topic registration in internal/server/kafka.go. Identify "
            "the function that registers it, the registered service handler, its business usecase "
            "method, and the reminder scheduler's port and concrete method. Report those five "
            "declarations, the registration, both calls between those layers, and the scheduler "
            "implementation relation. Explain the scheduling condition for an event. Query references "
            "for the exact business HandleTodoEvent method. Scope the answer to internal/server/kafka.go, "
            "internal/{service,biz}/todo_event.go, and internal/data/todo_reminder.go."
        ),
        symbols={
            "server.NewKafkaServer": (SERVER_KAFKA, "func NewKafkaServer("),
            "service.TodoEventHandler.HandleTodoEvent": (SERVICE_EVENT, "func (h *TodoEventHandler) HandleTodoEvent("),
            "biz.TodoEventUsecase.HandleTodoEvent": (BIZ_EVENT, "func (uc *TodoEventUsecase) HandleTodoEvent("),
            "biz.TodoReminderScheduler.ScheduleTodoReminder": (BIZ_EVENT, "ScheduleTodoReminder(ctx context.Context,"),
            "data.todoReminderScheduler.ScheduleTodoReminder": (DATA_REMINDER, "func (s *todoReminderScheduler) ScheduleTodoReminder("),
        },
        relations={
            ("registration", "server.NewKafkaServer", "service.TodoEventHandler.HandleTodoEvent"):
                (SERVER_KAFKA, "srv.Handle(kc.GetTodoEventsTopic(), todoEvents.HandleTodoEvent)"),
            ("call", "service.TodoEventHandler.HandleTodoEvent", "biz.TodoEventUsecase.HandleTodoEvent"):
                (SERVICE_EVENT, "h.uc.HandleTodoEvent(ctx, event)"),
            ("call", "biz.TodoEventUsecase.HandleTodoEvent", "biz.TodoReminderScheduler.ScheduleTodoReminder"):
                (BIZ_EVENT, "uc.scheduler.ScheduleTodoReminder(ctx,"),
            ("implementation", "data.todoReminderScheduler.ScheduleTodoReminder", "biz.TodoReminderScheduler.ScheduleTodoReminder"):
                (DATA_REMINDER, "func (s *todoReminderScheduler) ScheduleTodoReminder("),
        },
        reference_targets=("biz.TodoEventUsecase.HandleTodoEvent",),
        summary_patterns=(r"creat", r"unfinished|incomplete|not (?:yet |already )?complete|uncompleted|Completed\s*(?:==|is|=)\s*false|!.*Completed", r"schedul"),
    ),
    "outbox-dispatch": Case(
        question=(
            "Disambiguate the two PublishTodoEvent declarations in internal/biz/todo_event.go and "
            "internal/data/todo_event.go. Find the production caller in internal/data/todo.go and "
            "every production method in that same file that directly calls that caller. Report six "
            "declarations, the actual call sites, and the implementation relation. Inspect whether "
            "the publish call dispatches through the interface or the concrete receiver and explain "
            "what happens relative to commit. Query references for both PublishTodoEvent declarations "
            "and classify the call using the type at the call site. Limit the answer to the three listed files."
        ),
        symbols={
            "biz.TodoEventPublisher.PublishTodoEvent": (BIZ_EVENT, "PublishTodoEvent(context.Context, *TodoEvent)"),
            "data.todoOutboxWriter.PublishTodoEvent": (DATA_EVENT, "func (p todoOutboxWriter) PublishTodoEvent("),
            "data.todoRepo.writeTodo": (DATA_TODO, "func (r *todoRepo) writeTodo("),
            "data.todoRepo.CreateTodo": (DATA_TODO, "func (r *todoRepo) CreateTodo("),
            "data.todoRepo.UpdateTodo": (DATA_TODO, "func (r *todoRepo) UpdateTodo("),
            "data.todoRepo.DeleteTodo": (DATA_TODO, "func (r *todoRepo) DeleteTodo("),
        },
        relations={
            ("call", "data.todoRepo.CreateTodo", "data.todoRepo.writeTodo"):
                (DATA_TODO, "r.writeTodo(ctx, biz.TodoActionCreated"),
            ("call", "data.todoRepo.UpdateTodo", "data.todoRepo.writeTodo"):
                (DATA_TODO, "r.writeTodo(ctx, biz.TodoActionUpdated"),
            ("call", "data.todoRepo.DeleteTodo", "data.todoRepo.writeTodo"):
                (DATA_TODO, "r.writeTodo(ctx, biz.TodoActionDeleted"),
            ("call", "data.todoRepo.writeTodo", "data.todoOutboxWriter.PublishTodoEvent"):
                (DATA_TODO, "publisher.PublishTodoEvent(ctx,"),
            ("implementation", "data.todoOutboxWriter.PublishTodoEvent", "biz.TodoEventPublisher.PublishTodoEvent"):
                (DATA_EVENT, "func (p todoOutboxWriter) PublishTodoEvent("),
        },
        reference_targets=("biz.TodoEventPublisher.PublishTodoEvent", "data.todoOutboxWriter.PublishTodoEvent"),
        summary_patterns=(r"concrete|statically|static (?:type|call)|direct", r"before (?:the )?(?:transaction )?(?:tx\.)?commit|commit.*after|same transaction"),
    ),
}
