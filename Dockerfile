# Build stage — runs on the builder's native arch and cross-compiles to the
# target arch (fast, no emulation) since the binary is pure Go (CGO disabled).
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder
ARG TARGETOS TARGETARCH
# Version stamped into the binary (main.Version); CI passes the release tag.
ARG VERSION=dev

WORKDIR /app
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
# -trimpath drops local paths from the binary; -s -w strips debug info (~30%
# smaller image). Cache mounts keep rebuilds incremental.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags "-s -w -X main.Version=${VERSION}" -o gload .

# Runtime stage
FROM alpine:3.25

RUN apk add --no-cache ca-certificates tzdata

# Run as an unprivileged user. The app stores its SQLite DB under $HOME/.gload,
# so HOME must point at the user's home for DefaultDBPath to resolve.
RUN adduser -D -u 10001 -h /home/app app
ENV HOME=/home/app
# Inside a container the server must listen on all interfaces to be reachable
# through the published port (this also covers `docker run ... --web`, which
# replaces CMD). Off-loopback the server requires a GLOAD_TOKEN of 16+ chars:
#   docker run -e GLOAD_TOKEN=$(openssl rand -hex 24) -p 8080:8080 gload
ENV GLOAD_BIND=0.0.0.0

WORKDIR /app
COPY --from=builder /app/gload .
RUN mkdir -p /home/app/.gload && chown -R app:app /home/app
USER app

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD wget -qO- http://localhost:8080/health || exit 1

ENTRYPOINT ["./gload"]
CMD ["--web", "--port", "8080"]
