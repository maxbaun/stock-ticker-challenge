FROM golang:1.27.5-alpine AS builder

RUN apk add -U --no-cache git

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
