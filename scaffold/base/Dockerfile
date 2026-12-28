FROM golang:1.27.5 AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# The image tag or commit: docker build --build-arg VERSION=v1.2.3
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -ldflags "-X main.Version=${VERSION}" -o /out/server ./cmd/server

FROM debian:bookworm-slim AS runtime
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=builder /out/server ./server
COPY configs ./configs
USER 65532:65532
ENTRYPOINT ["./server"]

FROM node:24-bookworm-slim AS frontend-build
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM runtime AS frontend
ENV FRONTEND_ADDR=0.0.0.0:3000
EXPOSE 3000
COPY --from=frontend-build /src/web/dist/ ./web/dist/
CMD ["frontend"]

FROM runtime AS migration
COPY --chmod=0755 --from=arigaio/atlas:1.4.0-community /atlas /usr/local/bin/atlas
COPY atlas.hcl ./atlas.hcl
COPY deploy/migrations ./deploy/migrations
CMD ["migrate"]

FROM runtime AS backend
