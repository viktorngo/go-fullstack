package data

import (
	"context"
	"errors"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/go-kratos/kratos-layout/internal/biz"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Header keys set on every todo event record.
const (
	headerContentType = "content-type"
	headerEventType   = "event-type"
	contentTypeProto  = "application/x-protobuf"
)

var errTodoEventInvalid = errors.New("todo event without todo id")

type todoEventPublisher struct {
	data *Data
}

// NewTodoEventPublisher creates the Kafka-backed biz.TodoEventPublisher.
func NewTodoEventPublisher(data *Data) biz.TodoEventPublisher {
	return &todoEventPublisher{data: data}
}

// PublishTodoEvent writes the event keyed by todo id, so every change of one
// todo lands on the same partition and is consumed in order. It waits for the
// broker acknowledgement.
func (p *todoEventPublisher) PublishTodoEvent(ctx context.Context, e *biz.TodoEvent) error {
	if p.data.producer == nil {
		return nil
	}
	if e == nil || e.Todo == nil {
		return errTodoEventInvalid
	}
	value, err := proto.Marshal(newTodoEventMessage(e))
	if err != nil {
		return err
	}
	rec := &kgo.Record{
		Topic: p.data.todoEventsTopic,
		Key:   []byte(e.Todo.ID.String()),
		Value: value,
		Headers: []kgo.RecordHeader{
			{Key: headerContentType, Value: []byte(contentTypeProto)},
			{Key: headerEventType, Value: []byte("todo." + string(e.Action))},
		},
	}
	return p.data.producer.ProduceSync(ctx, rec).FirstErr()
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
