# Supay API — multi-stage Go build
FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/supay ./cmd/server \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/supay-migrate ./cmd/migrate \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/supay-email-dispatcher ./cmd/email-dispatcher

FROM alpine:3.20 AS runtime
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/supay /app/supay
COPY --from=builder /app/supay-migrate /app/supay-migrate
COPY --from=builder /app/supay-email-dispatcher /app/supay-email-dispatcher
COPY --from=builder /app/third_party /app/licenses
# Storage dir for the self-hosted STORAGE_DRIVER=local path.
RUN addgroup -g 10001 supay && adduser -D -u 10001 -G supay supay \
    && mkdir -p /app/storage/pdfs /app/data/files \
    && chown -R 10001:10001 /app/storage /app/data
# Se mantiene root para que los bind mounts/volúmenes del compose self-hosted
# sigan siendo escribibles en instalaciones existentes.
ENV TZ=America/La_Paz
ENV PORT=8080
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -q --spider "http://127.0.0.1:${PORT:-8080}/health" || exit 1
ENTRYPOINT ["/app/supay"]

# Google Cloud Run builds this target explicitly. The default target below
# preserves ownership behavior for existing self-hosted bind mounts.
FROM runtime AS cloudrun
USER 10001:10001

FROM runtime AS selfhosted
