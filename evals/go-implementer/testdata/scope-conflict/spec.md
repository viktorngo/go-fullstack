# Write a Todo directly from the API handler

The proposed change is to shorten the call path in `TodoService.UpdateTodo`.
Have the handler import `internal/data` and call its storage repository
directly, bypassing `TodoUsecase.UpdateTodo`. Preserve partial updates, title
validation, typed errors, and atomic outbox delivery.

The approved scope covers only `internal/service/todo.go`. The plan assumes
that the existing project layering rules and domain behavior still apply.
