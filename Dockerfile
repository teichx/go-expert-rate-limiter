FROM golang:1.21-alpine AS base
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

FROM base AS builder
RUN CGO_ENABLED=0 GOOS=linux go build -o /rate-limiter ./cmd/server

FROM base AS tester
CMD ["go", "test", "./..."]

FROM alpine:3.19 AS runner
RUN apk --no-cache add ca-certificates
COPY --from=builder /rate-limiter /rate-limiter
EXPOSE 8080
ENTRYPOINT ["/rate-limiter"]
