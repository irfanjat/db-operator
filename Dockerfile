FROM golang:1.23-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /workspace

COPY go.mod ./
ENV GONOSUMCHECK=* GONOSUMDB=* GOFLAGS=-mod=mod
RUN go mod download 2>&1 || true

COPY api/ api/
COPY controllers/ controllers/
COPY internal/ internal/
COPY main.go ./

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o manager main.go

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -u 1000 appuser

COPY --from=builder /workspace/manager /manager

USER appuser
ENTRYPOINT ["/manager"]
