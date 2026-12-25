# Testing and verification

Read the project's test commands and conventions. Test behavior through an existing
boundary rather than adding production interfaces solely to make mocking easy.
Use table-driven tests when cases share a meaningful structure, not as a rule.

For a reproducible bug, add a regression test, run it, and confirm failure is due
to the behavior being fixed rather than compilation or setup. Apply the fix and
run it again. For new logic, prefer this same test-first cycle. Refactors retain
behavioral tests. Documentation/format-only changes need the relevant simpler checks.

Cover important error/edge paths without mirroring implementation. A useful test
should identify the plausible production defect that would make it fail. Tests
must not pass solely because a mock repeats the implementation's expectations.

Use targeted checks while iterating and the project's required checks before delivery.
For concurrent changes, consider the race detector and cancellation/lifecycle tests;
record limitations. For a Go module, the default can be `go test ./...` and `go vet ./...`
when the project has no preferred commands. Run from the actual module root and
respect build tags. Do not silently install tooling or start external services.

Report commands, working directories, exit status, relevant failures, and coverage
limits. Describe exercised behavior: a package without local test files can still
be exercised by another package's tests. Test output from another agent must be
identified as supplied evidence.
After further source changes, rerun checks whose evidence is invalidated. Never
describe a skipped check or an earlier passing run as verification of the final code.

## Tests that a green `go test ./...` can miss

- **MySQL**: the storage tests that need MySQL skip when `MYSQL_TEST_DSN` is
  not set. After a change to a schema, migration or query, run
  `go test -count=1 -v ./internal/data/...` with it set to a disposable server
  and check that they ran. The project README shows how to start one; get
  authorization first. If you cannot, report these tests as not run. CI runs
  them in the `mysql-test` job.
- **Frontend**: `make test-frontend` runs Vitest in every installed frontend.
  Put a test beside the code as `*.test.ts` or `*.test.tsx`.
