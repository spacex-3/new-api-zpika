FROM --platform=$BUILDPLATFORM oven/bun:1.4.4 AS frontend
WORKDIR /src/web
COPY web/package.json web/bun.lock ./
RUN bun install --frozen-lockfile
COPY web/ ./
RUN bun x --no-install rsbuild build --config rsbuild.notification.config.ts

FROM --platform=$BUILDPLATFORM golang:1.26 AS backend
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY extensions/notification-center/go.mod extensions/notification-center/go.sum ./
RUN go mod download
COPY extensions/notification-center/*.go ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOWORK=off go build -trimpath -ldflags='-s -w' -o /notification-center .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && addgroup -g 10001 notify && adduser -D -u 10001 -G notify notify && mkdir /data && chown notify:notify /data
WORKDIR /app
COPY --from=backend /notification-center /app/notification-center
COPY --from=frontend /src/extensions/notification-center/ui /app/ui
COPY LICENSE /app/LICENSE
USER 10001:10001
ENV NOTIFY_LISTEN=0.0.0.0:8089 NOTIFY_ASSETS=/app/ui NOTIFY_STATE_PATH=/data/notification-state.json
EXPOSE 8089
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s CMD wget -q -O /dev/null http://127.0.0.1:8089/healthz || exit 1
ENTRYPOINT ["/app/notification-center"]
