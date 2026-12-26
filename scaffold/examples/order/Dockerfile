FROM golang:1.27.4 AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM debian:bookworm-slim AS runtime
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=builder /out/server ./server
COPY configs ./configs
USER 65532:65532
ENTRYPOINT ["./server"]

FROM node:24-bookworm-slim AS spa-source
WORKDIR /src
# The SPAs import the SDK that "make client-ts" generates here.
COPY clients/typescript/ ./clients/typescript/
COPY web/order.css web/orders.ts web/order-view.ts web/list-page.ts web/tsconfig.json ./web/

FROM spa-source AS vanilla-build
WORKDIR /src/web/frontend-vanilla
COPY web/frontend-vanilla/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/frontend-vanilla/ ./
RUN npm run build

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
ENV FRONTEND_ADDR=0.0.0.0:3000
EXPOSE 3000

FROM frontend-runtime AS frontend-vanilla
COPY --from=vanilla-build /src/web/frontend-vanilla/dist/ ./web/frontend-vanilla/dist/
CMD ["frontend-vanilla"]

FROM frontend-runtime AS frontend-react
COPY --from=react-build /src/web/frontend-react/dist/ ./web/frontend-react/dist/
CMD ["frontend-react"]

FROM frontend-runtime AS frontend-vue
COPY --from=vue-build /src/web/frontend-vue/dist/ ./web/frontend-vue/dist/
CMD ["frontend-vue"]

FROM runtime AS migration
COPY --from=arigaio/atlas:1.4.0-community /atlas /usr/local/bin/atlas
COPY atlas.hcl ./atlas.hcl
COPY deploy/migrations ./deploy/migrations
CMD ["migrate"]

FROM runtime AS backend
