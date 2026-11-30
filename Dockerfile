# Этап 1: сборка приложения
FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/file-manager ./cmd

# Этап 2: минимальный образ
FROM alpine:3.22

RUN apk add --no-cache ca-certificates \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=builder \
    --chown=app:app \
    /out/file-manager \
    /usr/local/bin/file-manager

RUN mkdir -p /app/storage \
    && chown -R app:app /app

USER app

ENTRYPOINT ["/usr/local/bin/file-manager"]
