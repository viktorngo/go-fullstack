.PHONY: config api build generate all test lint-arch

config:
	buf generate --template buf.gen.config.yaml

# The project ships without proto files, so there is nothing to generate yet.
# Add buf.api.yaml, buf.gen.yaml and buf.lock with your first proto under api/;
# README.md (Add your first resource) has their content.
api:
	@if [ -f buf.api.yaml ] && [ -f buf.gen.yaml ]; then \
		buf generate --config buf.api.yaml --template buf.gen.yaml; \
	else \
		echo "api: no protobuf sources to generate"; \
	fi

# The SDK is generated into the frontend, so it needs both components.
ifneq ($(and $(wildcard openapi-ts.config.mjs),$(wildcard web/package.json)),)
.PHONY: client-ts
client-ts: api
	npx --yes --package=@hey-api/openapi-ts@0.99.0 --package=typescript@5.9.3 openapi-ts
endif

ifneq ($(wildcard web/.lint/package.json),)
.PHONY: lint-frontend
lint-frontend:
	npm --prefix web/.lint ci
	npm --prefix web/.lint run lint
endif

ifneq ($(wildcard web/package.json),)
# npm writes this file last, so it tells when web/ was installed.
web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	npm --prefix web ci --no-audit --no-fund
	touch $@

.PHONY: frontend test-frontend
frontend: web/node_modules/.package-lock.json
	npm --prefix web run build

test-frontend: web/node_modules/.package-lock.json
	npm --prefix web test
endif

build:
	go build -o bin/server ./cmd/server

generate:
	go mod tidy
	go generate ./...
	go mod tidy

all: config
	@if [ -d api ]; then $(MAKE) api; fi
	$(MAKE) generate

test:
	go test ./...

# Check the import rules in .go-arch-lint.yml.
lint-arch:
	go run github.com/fe3dback/go-arch-lint@v1.19.3 check
