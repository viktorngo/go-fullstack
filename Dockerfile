# Stage 2: Build
FROM golang:1.27 AS builder

ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN make build

# Stage 2: Runtime
FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        netbase \
    && rm -rf /var/lib/apt/lists/*

RUN useradd -r -u 1001 -m appuser

WORKDIR /app

COPY --from=builder --chown=appuser:appuser /src/bin /app

RUN mkdir -p /data/conf && chown -R appuser:appuser /data/conf

USER appuser

EXPOSE 8000 9000

# API by default; the worker deployment runs: ./server worker -conf /data/conf
CMD ["./server", "-conf", "/data/conf"]