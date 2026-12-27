# <Feature>: implementation plan

Status: Draft

- Spec: `docs/specs/YYYY-MM-DD-<feature>.md`
- Branch: <new branch, the current branch, or "no Git repository, no commits">

## Task 1: <working result>

- Depends on: <task numbers or none>
- Runs: <in order, or parallel with task N>
- Layers: <`api`, `biz`, `data`, `service`, wiring, `web`>
- Files: <paths to create or change>
- Migration: <name of the new file in `deploy/migrations`, or none>
- Interfaces: <used and created, with signatures>
- Example: <file from the pattern map, or none and the guide to follow>
- Tests: <test names and what each proves>
- Check: `<command>` → <expected result>
- Commit: `<type: message>`

- [ ] Write the tests and see them fail for the intended reason
- [ ] Implement, and regenerate with <`make` command or nothing>
- [ ] Run the check

## Final check

- [ ] `go test ./...`, `go vet ./...` and `make lint-arch` pass
- [ ] MySQL tests ran, not skipped, and `make test-frontend` passes: <each one, or not affected>
- [ ] `docker compose build` passes: <or not affected>
- [ ] The change works on `docker compose up --build -d --wait`, with the user's permission: <or not affected>
- [ ] project-reviewer read the final source of every task, and every fix made after a review: <the last review of each task>
- [ ] Each acceptance criterion of the spec has evidence
