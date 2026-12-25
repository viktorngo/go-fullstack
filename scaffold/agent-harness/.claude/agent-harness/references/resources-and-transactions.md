# Resources and transactions

Track ownership and cleanup for response bodies, rows, files, locks, and transactions
through all return paths. Check delayed errors such as rows.Err where applicable.
Preserve cleanup behavior when moving or consolidating code.

For transactions, identify the invariant, commit boundary, rollback behavior, and
whether a retry can repeat side effects. Check database-enforced constraints and
concurrent callers before trusting check-then-write logic. Do not introduce a
transaction/retry abstraction without an actual need and project support.

A write based on an earlier read must fail when the row changed in between.
Match the version or state that was read in the `WHERE` clause, treat zero
affected rows as a conflict, and test two writers. This includes updates that
replay an event: a repeated or late event must not undo a newer change.

When a change and its event must both happen, write the event to the outbox in
the transaction of the change. Events of one resource must be published in the
order their changes were committed, also when a publish fails and is retried.
