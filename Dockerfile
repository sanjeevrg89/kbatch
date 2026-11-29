# Multi-stage build for kbatch CLI and Playground Server
FROM golang:1.25-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build CLI and playground server
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /kbatch ./cmd/kbatch/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /kbatch-playground ./cmd/kbatch-playground/

# Minimal non-root runtime image
FROM alpine:3.21

RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 1000 kbatch \
    && adduser -S -u 1000 -G kbatch kbatch

COPY --from=builder /kbatch /usr/local/bin/kbatch
COPY --from=builder /kbatch-playground /usr/local/bin/kbatch-playground

USER 1000:1000
EXPOSE 3000 8080

ENTRYPOINT ["kbatch"]
