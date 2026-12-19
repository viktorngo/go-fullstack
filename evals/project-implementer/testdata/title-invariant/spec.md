# Reject control characters in Todo titles

Todo titles appear on a single line. A new or explicitly updated title must
reject Unicode control characters, including tabs and newlines. Callers that
use `TodoUsecase.CreateTodo` and `TodoUsecase.UpdateTodo` directly must get the
same result as API callers. Return the existing typed invalid-argument error
before any repository write.

Preserve all other title validation and keep valid title text unchanged.
A partial update that omits the title must still work for a legacy record with
a control character in its title. Keep the existing protobuf, persistence,
and update-mask contracts.
