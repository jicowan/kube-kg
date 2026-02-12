# Build stage
FROM golang:1.25-alpine AS builder

# Install git for GOPROXY=direct
RUN apk add --no-cache git

WORKDIR /app

COPY go.mod go.sum ./
RUN GOPROXY=direct go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o /kube-kg ./cmd/kube-kg

# Final stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /root/

COPY --from=builder /kube-kg .

EXPOSE 8080

CMD ["./kube-kg"]
