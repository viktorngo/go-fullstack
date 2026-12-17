# Translate Todo storage constraint errors

A deployment may enforce a uniqueness constraint on Todo titles in its
database. When the Todo row insert or update fails with a storage constraint
violation, `TodoRepo.CreateTodo` and `TodoRepo.UpdateTodo` must return an error
matching `biz.ErrTodoInvalidArgument` through `errors.Is`. Keep the driver and
the persistence record inside the storage adapter. Keep `NewTodoRepo` returning
the `biz.TodoRepo` interface.

Keep the existing behavior for missing rows and unrelated failures. Preserve
the transaction that writes the Todo and its outbox event. A failed write must
leave the stored Todo and outbox unchanged. The database constraint is part of
this scenario's deployment and requires no schema change in the template.
