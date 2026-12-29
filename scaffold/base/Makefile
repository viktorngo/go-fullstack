VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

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

# The SDK is generated into the frontend. The config is there only with both the
# REST API and a frontend.
ifneq ($(wildcard web/openapi-ts.config.mjs),)
.PHONY: client-ts
client-ts: api web/node_modules/.package-lock.json
	cd web && npx --no-install openapi-ts
endif

ifneq ($(wildcard web/package.json),)
# npm writes this file last, so it tells when web/ was installed.
web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	npm --prefix web ci --no-audit --no-fund
	touch $@

.PHONY: frontend lint-frontend test-frontend
frontend: web/node_modules/.package-lock.json
	npm --prefix web run build

lint-frontend: web/node_modules/.package-lock.json
	npm --prefix web run lint

test-frontend: web/node_modules/.package-lock.json
	npm --prefix web test
endif

build:
	go build -ldflags "-X main.Version=$(VERSION)" -o bin/server ./cmd/server

generate:
	go mod tidy
	go generate ./...
	go mod tidy

all: config
	@if [ -d api ]; then $(MAKE) api; fi
	$(MAKE) generate

test:
	go test ./...

# @database mysql
ifneq ($(wildcard internal/data/migrations_test.go),)
# Run the storage tests on the MySQL of this project's Compose file. They create
# and drop databases of their own, so the development data stays. The password
# is read from the container and never printed.
.PHONY: test-db
test-db:
	docker compose up -d --wait mysql
	@password="$$(docker compose exec -T mysql printenv MYSQL_ROOT_PASSWORD)" && \
	address="$$(docker compose port mysql 3306)" && \
	export DATABASE_TEST_DSN="root:$$password@tcp($$address)/?timeout=5s" && \
	go test -count=1 ./internal/data/...
endif
# @end
# @database postgres
ifneq ($(wildcard internal/data/migrations_test.go),)
# Run the storage tests on the PostgreSQL of this project's Compose file. They
# create and drop databases of their own, so the development data stays.
.PHONY: test-db
test-db:
	docker compose up -d --wait postgres
	@user="$$(docker compose exec -T postgres printenv POSTGRES_USER)" && \
	address="$$(docker compose port postgres 5432)" && \
	export DATABASE_TEST_DSN="postgres://$$user@$$address/postgres?sslmode=disable" && \
	go test -count=1 ./internal/data/...
endif
# @end

# Check the import rules in .go-arch-lint.yml.
lint-arch:
	go run github.com/fe3dback/go-arch-lint@v1.19.3 check
