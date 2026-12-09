# Stage 1: Build
FROM golang:1.27.4 AS builder

ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -ldflags "-X main.Version=${VERSION}" -o /out/server ./cmd/server

# Stage 2: Runtime
FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        netbase \
    && rm -rf /var/lib/apt/lists/*

RUN useradd -r -u 1001 -m appuser

WORKDIR /app

COPY --from=builder --chown=appuser:appuser /out/server /app/server

RUN mkdir -p /data/conf && chown -R appuser:appuser /data/conf

USER appuser

EXPOSE 8000 8081 9000

# API by default; the worker deployment runs: ./server worker -conf /data/conf
CMD ["./server", "-conf", "/data/conf"]
