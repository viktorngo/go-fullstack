.PHONY: config api build generate all test

config:
	buf generate --template buf.gen.config.yaml

api:
	buf generate --config buf.api.yaml --template buf.gen.yaml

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
