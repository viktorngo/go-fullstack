# Errors and context

Trace errors and cancellation across actual callers. Preserve error identity when
callers use errors.Is/errors.As; do not replace an informative error with a string
or success. Follow the project's wrapping and logging conventions.

Pass the caller's context into downstream work when its lifetime belongs to the
request. Do not replace it with a background context to suppress cancellation.
Owned timeouts require cancel cleanup. Check both success and failure paths.
Make error/cancellation behavior visible through tests at the relevant boundary.
