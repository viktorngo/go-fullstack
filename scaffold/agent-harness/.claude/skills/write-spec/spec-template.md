# <Feature>

Status: Draft

## Purpose

<Who needs this, what they can do afterwards, and why now.>

## Scope

- In: <behavior this feature adds or changes>
- Out: <related behavior it leaves alone>

## Chosen approach

<The approach the user chose and why. One line for each rejected approach.>

## Layers

| Layer | Change |
| --- | --- |
| `api/` | <RPCs, messages, error reasons> |
| `internal/biz` | <domain objects, usecases, repo interface, business rules, errors> |
| `internal/data` | <persistence objects, queries, transactions, driver error mapping> |
| `deploy/migrations` | <tables and columns added, changed or dropped; what happens to existing rows> |
| `internal/service` | <input validation, DTO ↔ DO conversion> |
| `internal/server`, `cmd/server/components` | <registration, Wire, runtime modes> |
| `web/` | <screens, states, API calls. UI library: shadcn, or the one the user named or the app already has> |

## Components

<Installed components it uses. Each missing one with `go-fullstack add <component>`.>

## Acceptance criteria

- [ ] <Given an input or state, when something happens, then the exact result.>
- [ ] <The same for each error case.>
