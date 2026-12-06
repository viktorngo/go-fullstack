package service

import (
	"context"
	"errors"
	"fmt"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/transport/kafka"

	"google.golang.org/protobuf/proto"
)

// TodoEventHandler adapts todo change events consumed from Kafka to the
// TodoEventUsecase. It is the consumer-side counterpart of TodoService.
type TodoEventHandler struct {
	uc *biz.TodoEventUsecase
}

// NewTodoEventHandler creates a TodoEventHandler.
func NewTodoEventHandler(uc *biz.TodoEventUsecase) *TodoEventHandler {
	return &TodoEventHandler{uc: uc}
}

// HandleTodoEvent decodes one record and hands it to the usecase. Payloads
// that cannot be decoded or fail validation are marked permanent, so they go
// to the dead-letter topic without retries.
func (h *TodoEventHandler) HandleTodoEvent(ctx context.Context, msg *kafka.Message) error {
	var in v1.TodoEvent
	if err := proto.Unmarshal(msg.Value, &in); err != nil {
		return kafka.Permanent(fmt.Errorf("decode todo event: %w", err))
	}
	event, err := convertTodoEvent(&in)
	if err != nil {
		return kafka.Permanent(err)
	}
	if err := h.uc.HandleTodoEvent(ctx, event); err != nil {
		if errors.Is(err, biz.ErrTodoInvalidArgument) {
			return kafka.Permanent(err)
		}
		return err
	}
	return nil
}

// convertTodoEvent parses an incoming event into a DO. Unlike convertTodo, a
// valid id is required: an event is always about an existing todo.
func convertTodoEvent(in *v1.TodoEvent) (*biz.TodoEvent, error) {
	id, err := parseTodoID(in.GetTodo().GetId())
	if err != nil {
		return nil, err
	}
	todo := convertTodo(in.GetTodo())
	todo.ID = id
	return &biz.TodoEvent{
		Action:     biz.TodoAction(in.GetAction()),
		Todo:       todo,
		OccurredAt: in.GetEventTime().AsTime(),
	}, nil
}
