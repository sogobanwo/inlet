FROM golang:1.25.0-alpine AS builder
ARG SERVICE=api
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/app ./cmd/${SERVICE}

FROM alpine:3.20
RUN adduser -D -u 10001 app
WORKDIR /app
COPY --from=builder /out/app /app/app
COPY migrations /app/migrations
USER app
ENTRYPOINT ["/app/app"]
