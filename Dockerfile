# Multi-stage build for Taksha
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build CLI
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /taksha ./cmd/hpcparser/

# Build playground server
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /taksha-playground ./cmd/taksha-playground/

# Runtime image
FROM alpine:3.19

RUN apk add --no-cache ca-certificates

COPY --from=builder /taksha /usr/local/bin/taksha
COPY --from=builder /taksha-playground /usr/local/bin/taksha-playground

EXPOSE 3000 8080

ENTRYPOINT ["taksha"]
