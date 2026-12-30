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
respect build tags. Do not silently install tooling or start external services;
`make test-db` is the exception and needs no permission.

Report commands, working directories, exit status, relevant failures, and coverage
limits. Describe exercised behavior: a package without local test files can still
be exercised by another package's tests. Test output from another agent must be
identified as supplied evidence.
After further source changes, rerun checks whose evidence is invalidated. Never
describe a skipped check or an earlier passing run as verification of the final code.

## Tests that a green `go test ./...` can miss

- **Database**: the storage tests that need the project's database skip in
  `go test ./...`. After a change to a schema, migration or query, run
  `make test-db`. It starts only the database service of the project's Compose
  files and sets the variables the tests read; they use databases of their own,
  so the development data stays. Do not ask first, and do not start or ask for
  another database. When its port is taken, set the port variable that the
  project README lists. If Docker is not running, say so and report these tests
  as skipped. The default GitLab pipeline skips tests that need a live database.
- **Frontend**: `make test-frontend` runs Vitest in `web/`, and
  `make lint-frontend frontend` lints and builds it. Put a test beside the code
  as `*.test.ts` or `*.test.tsx`.
- **Configs**: `TestLoadShippedConfig` in `cmd/server` loads the real `configs/`.
  Keep it, and add a check there for a value your change cannot start without.
  Durations are in seconds (`86400s`); `24h` stops every process at startup.
- **Images**: run `docker compose build` after a change to the `Dockerfile`,
  `.dockerignore`, `go.mod`, `web/package.json`, or a file that `web/` imports
  from outside itself. An image contains only what the `Dockerfile` copies.
- **Running stack**: run `docker compose up --build -d --wait` after a change to
  `configs/`, a Compose file or a migration, and when a mode starts to use the
  database, a topic or Temporal. A Temporal client connects on first use, so a
  mode with the wrong address starts healthy and fails later: exercise the flow
  itself. Get authorization first, because this starts services and replaces the
  containers of a stack that is already running. If you cannot, report it as not
  run. With the `cronjob` mode installed, `--wait` exits 1 when the job ends, even
  if it succeeded: check in `docker compose ps --all` that `cronjob` exited with
  0 and every other mode is healthy.
