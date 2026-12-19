GOHOSTOS:=$(shell go env GOHOSTOS)
GOPATH:=$(shell go env GOPATH)
VERSION=$(shell git describe --tags --always)

.PHONY: init
# init env
init:
	go install github.com/google/wire/cmd/wire@latest
	go install github.com/bufbuild/buf/cmd/buf@latest

.PHONY: config
# generate internal proto
config:
	buf generate --template buf.gen.config.yaml

.PHONY: api
# generate api proto
api:
	@if [ -f buf.api.yaml ] && [ -f buf.gen.yaml ]; then \
		buf generate --config buf.api.yaml --template buf.gen.yaml; \
	else \
		echo "api: no protobuf sources to generate"; \
	fi

.PHONY: client-ts
# Generate the TypeScript REST client
client-ts: api
	npx --yes --package=@hey-api/openapi-ts@0.99.0 --package=typescript@5.9.3 openapi-ts

.PHONY: lint-frontend
lint-frontend:
	npm --prefix web/.lint ci
	npm --prefix web/.lint run lint

.PHONY: frontend frontend-react frontend-vue
# Build the selected SPA into web/<mode>/dist
frontend frontend-react frontend-vue:
	npm --prefix web/$@ ci
	npm --prefix web/$@ run build

.PHONY: harness-examples
# Regenerate the Todo reference examples shipped in the agent harness
harness-examples:
	go run ./scripts harness_examples

.PHONY: example-todo
# Materialize the Todo example project into DIR (must not exist; default: a new temp dir)
example-todo:
	@dir="$(DIR)"; \
		if [ -z "$$dir" ]; then dir="$$(mktemp -d)/todo"; fi; \
		go run ./scripts example_todo materialize "$$dir" && \
		printf '\nTodo project: %s\nEdit it there. Copy back into scaffold/examples/todo only files that exist there\nor are new and Todo-only (Go files as .go.tmpl); make shared-file changes in the root file.\n' "$$dir"

.PHONY: build
# build
build:
	mkdir -p bin/ && go build -ldflags "-X main.Version=$(VERSION)" -o ./bin/ ./...

.PHONY: cli
# Build the go-fullstack CLI
cli:
	mkdir -p bin/ && go build -o bin/go-fullstack .

.PHONY: generate
# generate
generate:
	# tidy first: wire type-checks the injectors and needs every new
	# dependency in go.sum, otherwise it emits "invalid type" placeholders.
	go mod tidy
	go generate ./...
	go mod tidy

.PHONY: all
# generate all
all:
	make api
	make config
	make generate

.PHONY: smoke-boilerplate
# Smoke-test the default skeleton build, generated Todo delivery, and React and Vue Compose stacks
smoke-boilerplate:
	go test -tags boilerplate_e2e -run '^TestSmoke(Skeleton|Boilerplate)$$' -count=1 -timeout=15m -v .

.PHONY: smoke-observability
# Start the observability stack, run the smoke suite, and open Grafana
smoke-observability:
	@# Dormant: the suite (tag observability_e2e) lives only in the Todo overlay
	@# and is rendered into no project. See README.md, "Dormant demo entry points".
	@test -f internal/observability/compose_test.go || { \
		echo 'smoke-observability is dormant: its tests live in scaffold/examples/todo/internal/observability/compose_*_test.go.tmpl and no project renders them yet.' >&2; \
		exit 1; }
	docker compose -f compose.yaml up -d --wait --no-recreate
	@set -e; \
		http_addr=$$(docker compose -f compose.yaml port api 8000); \
		grpc_addr=$$(docker compose -f compose.yaml port api 9000); \
		grafana_addr=$$(docker compose -f compose.yaml port observability 3000); \
		smoke_status=0; \
		TODO_HTTP_PORT="$${http_addr##*:}" TODO_GRPC_PORT="$${grpc_addr##*:}" \
			TODO_GRAFANA_PORT="$${grafana_addr##*:}" \
			go test -tags observability_e2e ./internal/observability -run '^TestComposeObservability$$' -count=1 -v || smoke_status=$$?; \
		dashboard_url="http://$$grafana_addr/d/todo-observability/todo-observability"; \
		printf '\nGrafana dashboard %s\n' "$$dashboard_url"; \
		case "$(GOHOSTOS)" in \
			darwin) open "$$dashboard_url" || : ;; \
			linux) if command -v xdg-open >/dev/null 2>&1; then \
				xdg-open "$$dashboard_url" >/dev/null 2>&1 & \
			fi ;; \
		esac; \
		exit "$$smoke_status"

# show help
help:
	@echo ''
	@echo 'Usage:'
	@echo ' make [target]'
	@echo ''
	@echo 'Targets:'
	@awk '/^[a-zA-Z\-\_0-9]+:/ { \
	helpMessage = match(lastLine, /^# (.*)/); \
		if (helpMessage) { \
			helpCommand = substr($$1, 0, index($$1, ":")); \
			helpMessage = substr(lastLine, RSTART + 2, RLENGTH); \
			printf "\033[36m%-22s\033[0m %s\n", helpCommand,helpMessage; \
		} \
	} \
	{ lastLine = $$0 }' $(MAKEFILE_LIST)

.DEFAULT_GOAL := help
