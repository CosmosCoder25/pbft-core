FROM golang:1.20-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY cmd cmd
COPY pkg pkg

RUN go build -o /app/node ./cmd/node

FROM alpine:latest

# Create non-root user
RUN adduser -D -g '' appuser

WORKDIR /app
COPY --from=builder /app/node .

# Ensure permissions
RUN chown appuser:appuser /app/node

USER appuser

EXPOSE 8080
ENTRYPOINT ["./node"]
