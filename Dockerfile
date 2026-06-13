FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o smart-retry-engine ./cmd

FROM alpine:3.20
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/smart-retry-engine .
EXPOSE 8080
ENV GIN_MODE=release
CMD ["./smart-retry-engine"]
