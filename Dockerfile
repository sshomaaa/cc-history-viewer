FROM golang:trixie AS builder

WORKDIR /build

COPY go.mod ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o cc-history-viewer ./cmd/cc-history-viewer

FROM debian:trixie-slim

COPY --from=builder /build/cc-history-viewer /usr/local/bin/cc-history-viewer

ENTRYPOINT ["cc-history-viewer"]
CMD ["--port", "8080"]
