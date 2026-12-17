# Concurrency

For each introduced or changed goroutine, identify who starts it, who stops it,
how it observes cancellation, and who waits for completion. Identify shared mutable
state and its synchronization. Establish channel ownership and close behavior.

Inspect blocked send/receive paths, shutdown, early returns, and error propagation.
Do not add goroutines for work that is adequately sequential. Use deterministic
synchronization in tests instead of arbitrary sleeps. The race detector only
observes exercised paths; a passing run is not proof that no race exists.
