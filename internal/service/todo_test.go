package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/go-kratos/kratos-layout/internal/biz"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

func newTestTodoService() *TodoService {
	uc := biz.NewTodoUsecase(newFakeTodoRepo())
	return NewTodoService(uc)
}

type concurrentUpdateRepo struct {
	*fakeTodoRepo
	mu    sync.Mutex
	reads chan struct{}
	write chan struct{}
}

func (r *concurrentUpdateRepo) FindByID(ctx context.Context, id uuid.UUID) (*biz.Todo, error) {
	r.mu.Lock()
	todo, err := r.fakeTodoRepo.FindByID(ctx, id)
	r.mu.Unlock()
	r.reads <- struct{}{}
	select {
	case <-r.write:
		return todo, err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (r *concurrentUpdateRepo) UpdateTodo(ctx context.Context, todo *biz.Todo, fields biz.TodoUpdateFields) (*biz.Todo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.fakeTodoRepo.UpdateTodo(ctx, todo, fields)
}

func TestTodoServiceConcurrentUpdatesPreserveUnmaskedFields(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	repo := &concurrentUpdateRepo{
		fakeTodoRepo: newFakeTodoRepo(),
		reads:        make(chan struct{}, 2),
		write:        make(chan struct{}),
	}
	created, err := repo.CreateTodo(ctx, &biz.Todo{Title: "before", Completed: true})
	if err != nil {
		t.Fatal(err)
	}
	svc := NewTodoService(biz.NewTodoUsecase(repo))
	id := created.ID.String()
	requests := []*v1.UpdateTodoRequest{
		{Todo: &v1.Todo{Id: id, Title: "after"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title"}}},
		{Todo: &v1.Todo{Id: id, Completed: false}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"completed"}}},
	}
	results := make(chan error, len(requests))
	for _, req := range requests {
		go func() {
			_, err := svc.UpdateTodo(ctx, req)
			results <- err
		}()
	}
	for range requests {
		select {
		case <-repo.reads:
		case <-ctx.Done():
			t.Fatal("both updates must read before either writes")
		}
	}
	close(repo.write)
	for range requests {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	got, err := repo.fakeTodoRepo.FindByID(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "after" || got.Completed {
		t.Fatalf("stored title=%q completed=%v after both updates succeeded, want after/false", got.Title, got.Completed)
	}
}

// fakeTodoRepo is an in-memory biz.TodoRepo used to test the service layer in
// isolation from the storage boundary. It preserves insertion order so list
// pagination is deterministic.
type fakeTodoRepo struct {
	order     []uuid.UUID
	todos     map[uuid.UUID]*biz.Todo
	createCtx context.Context
}

func newFakeTodoRepo() *fakeTodoRepo {
	return &fakeTodoRepo{todos: make(map[uuid.UUID]*biz.Todo)}
}

func (r *fakeTodoRepo) FindByID(_ context.Context, id uuid.UUID) (*biz.Todo, error) {
	todo, ok := r.todos[id]
	if !ok {
		return nil, biz.ErrTodoNotFound
	}
	return cloneTodo(todo), nil
}

func (r *fakeTodoRepo) ListTodos(_ context.Context, opts ...biz.ListOption) ([]*biz.Todo, error) {
	options := biz.ListOptions{Limit: 20}
	for _, opt := range opts {
		opt(&options)
	}
	if options.Offset < 0 || options.Limit <= 0 {
		return nil, biz.ErrTodoInvalidArgument
	}

	todos := make([]*biz.Todo, 0, len(r.todos))
	for _, id := range r.order {
		if todo, ok := r.todos[id]; ok {
			todos = append(todos, cloneTodo(todo))
		}
	}

	if options.Offset >= len(todos) {
		return []*biz.Todo{}, nil
	}
	end := min(options.Offset+options.Limit, len(todos))
	return todos[options.Offset:end], nil
}

func (r *fakeTodoRepo) CreateTodo(ctx context.Context, todo *biz.Todo) (*biz.Todo, error) {
	r.createCtx = ctx
	now := time.Now()
	todo = cloneTodo(todo)
	todo.ID = uuid.Must(uuid.NewV7())
	todo.Status = biz.TodoStatusActive
	todo.CreatedAt = now
	todo.UpdatedAt = now
	r.order = append(r.order, todo.ID)
	r.todos[todo.ID] = cloneTodo(todo)
	return cloneTodo(todo), nil
}

func (r *fakeTodoRepo) UpdateTodo(_ context.Context, todo *biz.Todo, fields biz.TodoUpdateFields) (*biz.Todo, error) {
	current, ok := r.todos[todo.ID]
	if !ok {
		return nil, biz.ErrTodoNotFound
	}
	updated := cloneTodo(current)
	if fields.Title {
		updated.Title = todo.Title
	}
	if fields.Content {
		updated.Content = todo.Content
	}
	if fields.Completed {
		updated.Completed = todo.Completed
	}
	updated.UpdatedAt = time.Now()
	r.todos[updated.ID] = cloneTodo(updated)
	return cloneTodo(updated), nil
}

func (r *fakeTodoRepo) DeleteTodo(_ context.Context, id uuid.UUID) error {
	if _, ok := r.todos[id]; !ok {
		return biz.ErrTodoNotFound
	}
	delete(r.todos, id)
	return nil
}

func cloneTodo(todo *biz.Todo) *biz.Todo {
	if todo == nil {
		return nil
	}
	clone := *todo
	return &clone
}

func TestTodoServiceCreateTodoPropagatesContext(t *testing.T) {
	repo := newFakeTodoRepo()
	uc := biz.NewTodoUsecase(repo)
	svc := NewTodoService(uc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	_, err := svc.CreateTodo(ctx, &v1.CreateTodoRequest{
		Todo: &v1.Todo{Title: "check context propagation"},
	})
	if err != nil {
		t.Fatalf("CreateTodo() error = %v", err)
	}
	if repo.createCtx != ctx {
		t.Fatal("CreateTodo did not forward the caller context to the repository")
	}
}

func TestTodoServiceCRUD(t *testing.T) {
	ctx := context.Background()
	svc := newTestTodoService()

	created, err := svc.CreateTodo(ctx, &v1.CreateTodoRequest{
		Todo: &v1.Todo{
			Title:     "write tests",
			Content:   "cover todo CRUD",
			Completed: false,
		},
	})
	if err != nil {
		t.Fatalf("CreateTodo() error = %v", err)
	}
	if _, err := uuid.Parse(created.GetId()); err != nil {
		t.Fatalf("CreateTodo() id = %q, want a UUID", created.GetId())
	}
	if created.GetCreatedAt() == nil || created.GetUpdatedAt() == nil {
		t.Fatal("CreateTodo() did not set timestamps")
	}
	if created.GetStatus() != v1.TodoStatus_TODO_STATUS_ACTIVE {
		t.Fatalf("CreateTodo() status = %v, want active", created.GetStatus())
	}

	got, err := svc.GetTodo(ctx, &v1.GetTodoRequest{Id: created.GetId()})
	if err != nil {
		t.Fatalf("GetTodo() error = %v", err)
	}
	if got.GetTitle() != "write tests" || got.GetContent() != "cover todo CRUD" {
		t.Fatalf("GetTodo() = %+v, want created todo", got)
	}

	updated, err := svc.UpdateTodo(ctx, &v1.UpdateTodoRequest{
		Todo: &v1.Todo{
			Id:        created.GetId(),
			Title:     "write service tests",
			Completed: true,
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"title", "completed"}},
	})
	if err != nil {
		t.Fatalf("UpdateTodo() error = %v", err)
	}
	if updated.GetTitle() != "write service tests" || !updated.GetCompleted() {
		t.Fatalf("UpdateTodo() = %+v, want updated title and completed", updated)
	}
	if updated.GetContent() != "cover todo CRUD" {
		t.Fatalf("UpdateTodo() content = %q, want original content", updated.GetContent())
	}
	// status is read-only: an update cannot move it, only DeleteTodo can.
	if updated.GetStatus() != v1.TodoStatus_TODO_STATUS_ACTIVE {
		t.Fatalf("UpdateTodo() status = %v, want active", updated.GetStatus())
	}

	if _, err := svc.DeleteTodo(ctx, &v1.DeleteTodoRequest{Id: created.GetId()}); err != nil {
		t.Fatalf("DeleteTodo() error = %v", err)
	}
	if _, err := svc.GetTodo(ctx, &v1.GetTodoRequest{Id: created.GetId()}); !kratoserrors.IsNotFound(err) {
		t.Fatalf("GetTodo() after delete error = %v, want not found", err)
	}
}

func TestTodoServiceListTodosPagination(t *testing.T) {
	ctx := context.Background()
	svc := newTestTodoService()

	for _, title := range []string{"first", "second", "third", "fourth"} {
		if _, err := svc.CreateTodo(ctx, &v1.CreateTodoRequest{Todo: &v1.Todo{Title: title}}); err != nil {
			t.Fatalf("CreateTodo(%q) error = %v", title, err)
		}
	}

	firstPage, err := svc.ListTodos(ctx, &v1.ListTodosRequest{PageSize: 2})
	if err != nil {
		t.Fatalf("ListTodos(first page) error = %v", err)
	}
	if len(firstPage.GetTodos()) != 2 {
		t.Fatalf("ListTodos(first page) len = %d, want 2", len(firstPage.GetTodos()))
	}
	if firstPage.GetNextPageToken() == "" {
		t.Fatal("ListTodos(first page) next_page_token is empty")
	}

	secondPage, err := svc.ListTodos(ctx, &v1.ListTodosRequest{
		PageSize:  2,
		PageToken: firstPage.GetNextPageToken(),
	})
	if err != nil {
		t.Fatalf("ListTodos(second page) error = %v", err)
	}
	if len(secondPage.GetTodos()) != 2 {
		t.Fatalf("ListTodos(second page) len = %d, want 2", len(secondPage.GetTodos()))
	}
	if secondPage.GetNextPageToken() != "" {
		t.Fatalf("ListTodos(second page) next_page_token = %q, want empty", secondPage.GetNextPageToken())
	}
	if secondPage.GetTodos()[0].GetTitle() != "third" {
		t.Fatalf("ListTodos(second page) title = %q, want third", secondPage.GetTodos()[0].GetTitle())
	}
}

func TestTodoServiceCapsPageSize(t *testing.T) {
	ctx := t.Context()
	svc := newTestTodoService()
	var lastID string
	for range maxPageSize + 1 {
		todo, err := svc.CreateTodo(ctx, &v1.CreateTodoRequest{Todo: &v1.Todo{Title: "paged todo"}})
		if err != nil {
			t.Fatal(err)
		}
		lastID = todo.GetId()
	}
	stream := &watchTodosStream{fakeServerStream: fakeServerStream{ctx: ctx}}
	if err := svc.WatchTodos(&v1.WatchTodosRequest{PageSize: maxPageSize + 20}, stream); err != nil {
		t.Fatal(err)
	}
	if len(stream.events) != maxPageSize {
		t.Fatalf("WatchTodos sent %d events, want %d", len(stream.events), maxPageSize)
	}
	first, err := svc.ListTodos(ctx, &v1.ListTodosRequest{PageSize: maxPageSize + 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.GetTodos()) != maxPageSize || first.GetNextPageToken() == "" {
		t.Fatalf("ListTodos returned %d rows and token %q, want %d rows and a token", len(first.GetTodos()), first.GetNextPageToken(), maxPageSize)
	}
	last, err := svc.ListTodos(ctx, &v1.ListTodosRequest{PageSize: 1, PageToken: first.GetNextPageToken()})
	if err != nil {
		t.Fatal(err)
	}
	if len(last.GetTodos()) != 1 || last.GetTodos()[0].GetId() != lastID || last.GetNextPageToken() != "" {
		t.Fatalf("ListTodos continuation = %v, want the final row and no token", last)
	}
}

func TestTodoServiceListTodosFilterAndOrderByValidation(t *testing.T) {
	ctx := context.Background()
	svc := newTestTodoService()

	for _, todo := range []*v1.Todo{
		{Title: "write docs", Content: "public docs", Completed: true},
		{Title: "fix bug", Content: "private bug", Completed: false},
		{Title: "fix api", Content: "public api", Completed: true},
	} {
		if _, err := svc.CreateTodo(ctx, &v1.CreateTodoRequest{Todo: todo}); err != nil {
			t.Fatalf("CreateTodo(%q) error = %v", todo.GetTitle(), err)
		}
	}

	// The fake repo ignores filter and order_by; this asserts the service
	// accepts and forwards them. See internal/data for the SQL translation.
	reply, err := svc.ListTodos(ctx, &v1.ListTodosRequest{
		PageSize: 10,
		Filter:   `title:"fix" AND completed`,
		OrderBy:  "title desc",
	})
	if err != nil {
		t.Fatalf("ListTodos(filter/order) error = %v", err)
	}
	if len(reply.GetTodos()) != 3 {
		t.Fatalf("ListTodos(filter/order) len = %d, want 3", len(reply.GetTodos()))
	}
	if reply.GetTodos()[0].GetTitle() != "write docs" {
		t.Fatalf("ListTodos(filter/order) first title = %q, want insertion order", reply.GetTodos()[0].GetTitle())
	}
}

func TestTodoServiceValidation(t *testing.T) {
	ctx := context.Background()
	svc := newTestTodoService()
	missingID := uuid.Must(uuid.NewV7()).String()

	if _, err := svc.CreateTodo(ctx, &v1.CreateTodoRequest{Todo: &v1.Todo{Title: " "}}); !kratoserrors.IsBadRequest(err) {
		t.Fatalf("CreateTodo(empty title) error = %v, want bad request", err)
	}
	if _, err := svc.GetTodo(ctx, &v1.GetTodoRequest{Id: "not-a-uuid"}); !kratoserrors.IsBadRequest(err) {
		t.Fatalf("GetTodo(malformed id) error = %v, want bad request", err)
	}
	if _, err := svc.DeleteTodo(ctx, &v1.DeleteTodoRequest{Id: ""}); !kratoserrors.IsBadRequest(err) {
		t.Fatalf("DeleteTodo(empty id) error = %v, want bad request", err)
	}
	if _, err := svc.UpdateTodo(ctx, &v1.UpdateTodoRequest{
		Todo:       &v1.Todo{Id: missingID, Title: "missing mask"},
		UpdateMask: &fieldmaskpb.FieldMask{},
	}); !kratoserrors.IsBadRequest(err) {
		t.Fatalf("UpdateTodo(empty mask) error = %v, want bad request", err)
	}
	if _, err := svc.DeleteTodo(ctx, &v1.DeleteTodoRequest{Id: missingID}); !kratoserrors.IsNotFound(err) {
		t.Fatalf("DeleteTodo(missing id) error = %v, want not found", err)
	}
}

func TestTodoServiceUpdateRejectsInvalidMaskBeforeLookup(t *testing.T) {
	svc := newTestTodoService()
	missingID := uuid.Must(uuid.NewV7()).String()
	for _, paths := range [][]string{
		{"titel"}, {"status"}, {"created_at.seconds"}, {"*", "title"}, {"title", "titel"},
	} {
		_, err := svc.UpdateTodo(t.Context(), &v1.UpdateTodoRequest{
			Todo:       &v1.Todo{Id: missingID, Title: "new title"},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
		})
		if !errors.Is(err, biz.ErrTodoInvalidArgument) {
			t.Errorf("UpdateTodo(mask = %q) returned %v, want invalid argument before lookup", paths, err)
		}
	}
}

func TestTodoServiceTextLength(t *testing.T) {
	repo := newFakeTodoRepo()
	svc := NewTodoService(biz.NewTodoUsecase(repo))
	boundary := strings.Repeat("界", 255)
	saved, err := svc.CreateTodo(t.Context(), &v1.CreateTodoRequest{Todo: &v1.Todo{Title: boundary, Content: boundary}})
	if err != nil {
		t.Fatalf("creating with 255 characters per field: %v", err)
	}
	tooLong := boundary + "界"
	for _, tc := range []struct {
		field string
		todo  *v1.Todo
	}{
		{"title", &v1.Todo{Title: tooLong}},
		{"content", &v1.Todo{Title: "valid", Content: tooLong}},
	} {
		t.Run(tc.field, func(t *testing.T) {
			_, createErr := svc.CreateTodo(t.Context(), &v1.CreateTodoRequest{Todo: tc.todo})
			tc.todo.Id = saved.GetId()
			_, updateErr := svc.UpdateTodo(t.Context(), &v1.UpdateTodoRequest{
				Todo: tc.todo, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{tc.field}},
			})
			for _, err := range []error{createErr, updateErr} {
				if !errors.Is(err, biz.ErrTodoInvalidArgument) || kratoserrors.Code(err) != http.StatusBadRequest || status.Code(err) != codes.InvalidArgument {
					t.Errorf("got %v, want HTTP 400 and gRPC InvalidArgument", err)
				}
			}
		})
	}
	current, err := svc.GetTodo(t.Context(), &v1.GetTodoRequest{Id: saved.GetId()})
	if err != nil || len(repo.todos) != 1 || current.GetTitle() != boundary || current.GetContent() != boundary {
		t.Fatalf("rejected mutations changed the repository: %v", err)
	}
}

func TestTodoServiceListAndWatchRejectInvalidQueries(t *testing.T) {
	svc := newTestTodoService()
	for _, req := range []*v1.ListTodosRequest{
		{PageToken: "bad-token"}, {Filter: `unknown:"value"`}, {OrderBy: "content"},
	} {
		_, listErr := svc.ListTodos(t.Context(), req)
		stream := &watchTodosStream{fakeServerStream: fakeServerStream{ctx: t.Context()}}
		watchErr := svc.WatchTodos(&v1.WatchTodosRequest{
			PageToken: req.GetPageToken(), Filter: req.GetFilter(), OrderBy: req.GetOrderBy(),
		}, stream)
		for _, err := range []error{listErr, watchErr} {
			if !errors.Is(err, biz.ErrTodoInvalidArgument) || kratoserrors.Code(err) != http.StatusBadRequest || status.Code(err) != codes.InvalidArgument {
				t.Errorf("query %v returned %v, want HTTP 400 and gRPC InvalidArgument", req, err)
			}
		}
	}
}

func TestTodoServiceWatchTodos(t *testing.T) {
	ctx := context.Background()
	svc := newTestTodoService()

	for _, todo := range []*v1.Todo{
		{Title: "open task", Completed: false},
		{Title: "done task", Completed: true},
	} {
		if _, err := svc.CreateTodo(ctx, &v1.CreateTodoRequest{Todo: todo}); err != nil {
			t.Fatalf("CreateTodo(%q) error = %v", todo.GetTitle(), err)
		}
	}

	stream := &watchTodosStream{fakeServerStream: fakeServerStream{ctx: ctx}}
	if err := svc.WatchTodos(&v1.WatchTodosRequest{
		PageSize: 10,
	}, stream); err != nil {
		t.Fatalf("WatchTodos() error = %v", err)
	}
	if len(stream.events) != 2 {
		t.Fatalf("WatchTodos() events len = %d, want 2", len(stream.events))
	}
	if stream.events[0].GetAction() != "snapshot" || stream.events[0].GetTodo().GetTitle() != "open task" {
		t.Fatalf("WatchTodos() event = %+v, want open snapshot", stream.events[0])
	}
}

func TestTodoServiceSyncTodos(t *testing.T) {
	ctx := context.Background()
	svc := newTestTodoService()

	// Seed a record so the update and delete actions have a real target.
	seeded, err := svc.CreateTodo(ctx, &v1.CreateTodoRequest{Todo: &v1.Todo{Title: "seeded todo"}})
	if err != nil {
		t.Fatalf("CreateTodo() error = %v", err)
	}

	stream := &syncTodosStream{
		fakeServerStream: fakeServerStream{ctx: ctx},
		requests: []*v1.SyncTodoRequest{
			{
				Action: "create",
				Todo:   &v1.Todo{Title: "streamed todo", Content: "from bidi stream"},
			},
			{
				Action: "update",
				Todo:   &v1.Todo{Id: seeded.GetId(), Completed: true},
				UpdateMask: &fieldmaskpb.FieldMask{
					Paths: []string{"completed"},
				},
			},
			{
				Action: "delete",
				Id:     seeded.GetId(),
			},
		},
	}

	if err := svc.SyncTodos(stream); err != nil {
		t.Fatalf("SyncTodos() error = %v", err)
	}
	if got := len(stream.events); got != 3 {
		t.Fatalf("SyncTodos() events len = %d, want 3", got)
	}
	if stream.events[0].GetAction() != "created" || stream.events[0].GetTodo().GetTitle() != "streamed todo" {
		t.Fatalf("SyncTodos() create event = %+v, want created todo", stream.events[0])
	}
	if stream.events[1].GetAction() != "updated" || !stream.events[1].GetTodo().GetCompleted() {
		t.Fatalf("SyncTodos() update event = %+v, want completed update", stream.events[1])
	}
	if stream.events[2].GetAction() != "deleted" || stream.events[2].GetTodo().GetId() != seeded.GetId() {
		t.Fatalf("SyncTodos() delete event = %+v, want deleted seeded id", stream.events[2])
	}

	// Events carry the reply the handler already built, so the server-assigned
	// timestamps survive. Round-tripping through a DO would zero them.
	for _, i := range []int{0, 1} {
		todo := stream.events[i].GetTodo()
		if todo.GetCreatedAt() == nil || todo.GetCreatedAt().AsTime().IsZero() {
			t.Errorf("event %d created_at = %v, want the server timestamp", i, todo.GetCreatedAt())
		}
		if todo.GetUpdatedAt() == nil || todo.GetUpdatedAt().AsTime().IsZero() {
			t.Errorf("event %d updated_at = %v, want the server timestamp", i, todo.GetUpdatedAt())
		}
	}
	for i, event := range stream.events {
		if event.GetEventTime() == nil || event.GetEventTime().AsTime().IsZero() {
			t.Errorf("event %d event_time = %v, want a timestamp", i, event.GetEventTime())
		}
	}
}

type fakeServerStream struct {
	ctx context.Context
}

func (s fakeServerStream) SetHeader(metadata.MD) error  { return nil }
func (s fakeServerStream) SendHeader(metadata.MD) error { return nil }
func (s fakeServerStream) SetTrailer(metadata.MD)       {}
func (s fakeServerStream) Context() context.Context     { return s.ctx }
func (s fakeServerStream) SendMsg(any) error            { return nil }
func (s fakeServerStream) RecvMsg(any) error            { return nil }

type watchTodosStream struct {
	fakeServerStream
	events []*v1.TodoEvent
}

func (s *watchTodosStream) Send(event *v1.TodoEvent) error {
	s.events = append(s.events, event)
	return nil
}

type syncTodosStream struct {
	fakeServerStream
	requests []*v1.SyncTodoRequest
	events   []*v1.TodoEvent
}

func (s *syncTodosStream) Recv() (*v1.SyncTodoRequest, error) {
	if len(s.requests) == 0 {
		return nil, io.EOF
	}
	req := s.requests[0]
	s.requests = s.requests[1:]
	return req, nil
}

func (s *syncTodosStream) Send(event *v1.TodoEvent) error {
	s.events = append(s.events, event)
	return nil
}
