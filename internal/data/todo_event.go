package data

import (
	"context"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/data/ent"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Header keys set on every todo event record.
const (
	headerContentType = "content-type"
	headerEventID     = "event-id"
	headerEventSeq    = "event-sequence"
	headerEventType   = "event-type"
	contentTypeProto  = "application/x-protobuf"
)

var _ biz.TodoEventPublisher = todoOutboxWriter{}

type todoOutboxWriter struct {
	table *ent.TodoOutboxClient
}

// PublishTodoEvent enqueues the Kafka record on the transaction's outbox table.
func (p todoOutboxWriter) PublishTodoEvent(ctx context.Context, e *biz.TodoEvent) error {
	value, err := proto.Marshal(newTodoEventMessage(e))
	if err != nil {
		return err
	}
	headers := make(propagation.MapCarrier)
	otel.GetTextMapPropagator().Inject(ctx, headers)
	return p.table.Create().
		SetTodoID(e.Todo.ID).
		SetEventType("todo." + string(e.Action)).
		SetPayload(value).
		SetTraceHeaders(headers).
		Exec(ctx)
}

// newTodoEventMessage converts the DO into the record value. The schema is the
// public api TodoEvent message, shared with every consumer of the topic, so
// for this store the api message is the persistent shape (see AGENTS.md).
func newTodoEventMessage(e *biz.TodoEvent) *v1.TodoEvent {
	t := e.Todo
	todo := &v1.Todo{
		Id:        t.ID.String(),
		Title:     t.Title,
		Content:   t.Content,
		Completed: t.Completed,
		// biz.TodoStatus mirrors the api enum values.
		Status: v1.TodoStatus(t.Status),
	}
	if !t.CreatedAt.IsZero() {
		todo.CreatedAt = timestamppb.New(t.CreatedAt)
	}
	if !t.UpdatedAt.IsZero() {
		todo.UpdatedAt = timestamppb.New(t.UpdatedAt)
	}
	return &v1.TodoEvent{
		Action:    string(e.Action),
		Todo:      todo,
		EventTime: timestamppb.New(e.OccurredAt),
	}
}
