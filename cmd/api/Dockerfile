FROM golang:1.27.4-alpine3.24 AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/vendora-api ./cmd/api

FROM alpine:3.24.4
WORKDIR /app

RUN apk --no-cache add ca-certificates tzdata \
    && adduser -D -g '' appuser

COPY --from=builder --chown=appuser:appuser /out/vendora-api ./vendora-api

USER appuser

EXPOSE 8080

CMD ["./vendora-api"]
