FROM golang:1.27.5-alpine AS base

RUN apk add -U --no-cache git

FROM base AS dev

RUN go install github.com/cespare/reflex@v0.3.2

WORKDIR /app

CMD ["reflex", "-c", "build/package/stock-ticker-challenge-api/reflex.conf"]

FROM base AS builder

WORKDIR /build

COPY go.mod go.sum* ./

RUN go mod download

COPY . .

RUN CGO_ENABLED=0 go build -trimpath -o stock-ticker-challenge-api ./cmd/stock-ticker-challenge-api

FROM alpine:3.25

RUN apk add --no-cache ca-certificates \
 && adduser -D -H -u 10001 service

USER 10001

COPY --from=builder /build/stock-ticker-challenge-api /stock-ticker-challenge-api

ENTRYPOINT ["/stock-ticker-challenge-api"]
