GOHOSTOS:=$(shell go env GOHOSTOS)

# The frontend of the generated projects, one per project: react, vue or vanilla.
FRONTEND ?= react
# Components every skeleton check generates: all backend components, oauth2 and
# the frontend.
ALL_COMPONENTS=rest,grpc,consumer,worker,oauth2,cronjob,frontend-$(FRONTEND)

# The module path the template sources are written with; a project generated
# with it gets files that can be copied back verbatim.
TEMPLATE_MODULE=github.com/viktorngo/go-fullstack

# The project skeleton lives in scaffold/base (Go sources as .go.tmpl) and the
# example in scaffold/examples/order. Neither builds or generates in place:
# their generated files are refreshed in a generated project and copied back
# with the .tmpl suffix (skeleton-generated for scaffold/base; example-order and
# the steps in scaffold/examples/order/README.md for the overlay).

.PHONY: init
# Install Buf, which `go-fullstack new` and the tests need
init:
	go install github.com/bufbuild/buf/cmd/buf@v1.76.0

.PHONY: cli
# Build the go-fullstack CLI
cli:
	mkdir -p bin/ && go build -o bin/go-fullstack .

.PHONY: test
# Vet and test the CLI (go test -short skips generated-project builds)
test:
	go vet ./...
	go test ./...

.PHONY: test-skeleton
# Generate an example-none project with every component into DIR (must not exist; default: a new temp dir), then vet and test it
test-skeleton:
	@dir="$(DIR)"; \
		if [ -z "$$dir" ]; then dir="$$(mktemp -d)/skeleton"; fi; \
		go run . new "$$dir" --module example.com/acme/skeleton --components $(ALL_COMPONENTS) && \
		cd "$$dir" && go vet ./... && go test ./... && \
		printf '\nSkeleton project: %s\n' "$$dir"

.PHONY: skeleton-generated
# Regenerate scaffold/base's wire_gen.go.tmpl and conf.pb.go.tmpl in a generated project and copy them back
skeleton-generated:
	@dir="$$(mktemp -d)/skeleton"; \
		go run . new "$$dir" --module $(TEMPLATE_MODULE) --components $(ALL_COMPONENTS) && \
		cd "$$dir" && make config generate && \
		for f in internal/conf/conf.pb.go cmd/server/components/*/wire_gen.go; do \
			cp "$$f" "$(CURDIR)/scaffold/base/$$f.tmpl" || exit 1; \
		done && \
		printf '\nCopied the generated files back from %s; review git diff scaffold/base.\n' "$$dir"

.PHONY: harness-examples
# Regenerate the Order reference examples shipped in the agent harness
harness-examples:
	go run ./scripts harness_examples

.PHONY: example-order
# Materialize the example project with FRONTEND into DIR (must not exist; default: a new temp dir)
example-order:
	@dir="$(DIR)"; \
		if [ -z "$$dir" ]; then dir="$$(mktemp -d)/order"; fi; \
		go run ./scripts example_order materialize "$$dir" $(FRONTEND) && \
		printf '\nExample project: %s\nEdit it there. Copy back into scaffold/examples/order only files that exist there\nor are new and example-only (Go files as .go.tmpl); make shared-file changes in scaffold/base.\n' "$$dir"

.PHONY: smoke-boilerplate
# Smoke-test the default skeleton build, generated Order delivery, and React and Vue Compose stacks
smoke-boilerplate:
	go test -tags boilerplate_e2e -run '^TestSmoke(Skeleton|Boilerplate)$$' -count=1 -timeout=15m -v ./internal/project

.PHONY: smoke-observability
# Dormant: the observability demo has no smoke suite since the Todo example was removed
smoke-observability:
	@echo 'smoke-observability is dormant: its Todo-era suite was removed with the Todo example, and the observability demo has not caught up with the Order API. See demos/README.md, "Dormant demo entry points".' >&2
	@exit 1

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
