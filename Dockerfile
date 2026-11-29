FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/yo-git ./cmd/yo-git

FROM alpine:3.21
RUN apk add --no-cache git ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/yo-git /usr/local/bin/yo-git
VOLUME ["/data"]
EXPOSE 3000
ENTRYPOINT ["yo-git", "-addr", ":3000", "-data", "/data"]
