# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM node:22-alpine AS web-builder
WORKDIR /src
RUN corepack enable && corepack prepare pnpm@10.18.3 --activate
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY packages ./packages
COPY apps/web ./apps/web
COPY apps/desktop/package.json ./apps/desktop/package.json
COPY apps/mobile/package.json ./apps/mobile/package.json
RUN pnpm install --frozen-lockfile && pnpm --filter @opsdock/web build

FROM --platform=$BUILDPLATFORM golang:alpine AS go-builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=dev
WORKDIR /src
ENV GOTOOLCHAIN=auto
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY plugins ./plugins
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -mod=readonly -trimpath \
    -ldflags "-s -w -X example.com/opsdock/internal/kernel.Version=${VERSION}" \
    -o /out/opsdock ./cmd/opsdock

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 opsdock
WORKDIR /app
COPY --from=go-builder /out/opsdock /usr/local/bin/opsdock
COPY --from=web-builder /src/apps/web/dist /app/web
COPY configs /app/configs
RUN mkdir -p /data && chown -R opsdock:opsdock /app /data
USER opsdock
EXPOSE 8080
ENV OPSDOCK_HTTP_STATIC_DIR=/app/web
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/health/ready || exit 1
ENTRYPOINT ["/usr/local/bin/opsdock"]
CMD ["start", "--config", "/app/configs/server.yaml", "--listen", "0.0.0.0:8080"]
