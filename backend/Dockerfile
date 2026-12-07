# syntax=docker/dockerfile:1.7

FROM golang:1.26.11-alpine3.24 AS dependencies

RUN apk add --no-cache \
    ca-certificates \
    git \
    tzdata

WORKDIR /app

COPY go.mod go.sum ./

RUN go mod download


FROM dependencies AS development

RUN go install github.com/air-verse/air@v1.67.4

COPY . .

EXPOSE 8080

CMD ["air", "-c", ".air.toml"]


FROM dependencies AS builder

COPY . .

RUN CGO_ENABLED=0 \
    GOOS=linux \
    go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/market-research-api \
    ./cmd/api


FROM alpine:3.24 AS production

RUN apk add --no-cache \
    ca-certificates \
    tzdata \
    && addgroup -S app \
    && adduser -S app -G app \
    && mkdir -p /app/logs \
    && chown -R app:app /app

WORKDIR /app

COPY --from=builder --chown=app:app \
    /out/market-research-api \
    /app/market-research-api

COPY --chown=app:app config /app/config

USER app

EXPOSE 8080

ENTRYPOINT ["/app/market-research-api"]