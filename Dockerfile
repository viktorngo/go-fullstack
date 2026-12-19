FROM golang:1.27.4 AS builder

ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -ldflags "-X main.Version=${VERSION}" -o /out/server ./cmd/server

FROM debian:bookworm-slim AS runtime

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

FROM node:24-bookworm-slim AS spa-source
WORKDIR /src
# The root tree is the Todo-free skeleton: each SPA tsconfig extends this
# shared file and nothing else under web/ or clients/ is needed.
COPY web/tsconfig.json ./web/

FROM spa-source AS react-build
WORKDIR /src/web/frontend-react
COPY web/frontend-react/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/frontend-react/ ./
RUN npm run build

FROM spa-source AS vue-build
WORKDIR /src/web/frontend-vue
COPY web/frontend-vue/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/frontend-vue/ ./
RUN npm run build

FROM runtime AS frontend-runtime
COPY scaffold/configs/config.yaml /data/conf/config.yaml
ENV FRONTEND_ADDR=0.0.0.0:3000
EXPOSE 3000

FROM frontend-runtime AS frontend-react
COPY --from=react-build /src/web/frontend-react/dist/ ./web/frontend-react/dist/
CMD ["./server", "frontend-react", "-conf", "/data/conf"]

FROM frontend-runtime AS frontend-vue
COPY --from=vue-build /src/web/frontend-vue/dist/ ./web/frontend-vue/dist/
CMD ["./server", "frontend-vue", "-conf", "/data/conf"]

# The skeleton has no schema: atlas.hcl and deploy/migrations belong to the
# Todo example (scaffold/examples/todo), whose Dockerfile adds Atlas.
FROM runtime AS backend
