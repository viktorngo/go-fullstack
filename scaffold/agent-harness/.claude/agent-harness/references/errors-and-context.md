# Errors and context

Trace errors and cancellation across actual callers. Preserve error identity when
callers use errors.Is/errors.As; do not replace an informative error with a string
or success. Follow the project's wrapping and logging conventions.

Pass the caller's context into downstream work when its lifetime belongs to the
request. Do not replace it with a background context to suppress cancellation.
Owned timeouts require cancel cleanup. Check both success and failure paths.
Make error/cancellation behavior visible through tests at the relevant boundary.

## What the client receives

`observability.Server` decides what leaves the process. A Kratos error with a
code other than 500 reaches the client with its reason and message unchanged.
A canceled or expired context becomes 499 or 504, and a gRPC status that blames
the request passes through. Every other error becomes `internal error`, and the
original goes to the log.

- Write the message of a typed error for the client. Attach the internal cause
  with `WithCause`; do not format it into the message.
- Return an unexpected driver or network error wrapped with `%w`. Do not turn
  it into a typed error just to give it a status.
- Register a hand-written HTTP handler so that it runs through `ctx.Middleware`.
  Otherwise its errors are not masked.

A Kafka handler has no client. The error it returns decides what happens to the
message: `kafka.Permanent` sends it to the dead-letter topic at once, any other
error is retried first. Use `kafka.Permanent` for input that no retry can fix.
