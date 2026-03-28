FROM golang:1.22-alpine AS builder

WORKDIR /app

COPY go.mod ./
COPY . .
RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -o invoya ./cmd/invoya

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/invoya /usr/local/bin/invoya
COPY --from=builder /app/migrations /migrations

ENV TZ=Asia/Kolkata

EXPOSE 8080

CMD ["invoya"]
