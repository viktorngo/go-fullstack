# Resources and transactions

Track ownership and cleanup for response bodies, rows, files, locks, and transactions
through all return paths. Check delayed errors such as rows.Err where applicable.
Preserve cleanup behavior when moving or consolidating code.

For transactions, identify the invariant, commit boundary, rollback behavior, and
whether a retry can repeat side effects. Check database-enforced constraints and
concurrent callers before trusting check-then-write logic. Do not introduce a
transaction/retry abstraction without an actual need and project support.
