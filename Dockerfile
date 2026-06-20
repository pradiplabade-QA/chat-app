FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN go build -o chatapp ./cmd/server

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/chatapp .
COPY --from=builder /app/frontend ./frontend
EXPOSE 8080
CMD ["./chatapp"]