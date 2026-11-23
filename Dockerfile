# syntax=docker/dockerfile:1.7
#
# research-portal-studio — minimal scratch image.
#
# Contract (README.md, docs/dev/ARCHITECTURE.md):
#   go build -trimpath -ldflags="-s -w" -o bin/portal ./cmd/portal
#   portal build --source <corpus> --output <dir>
#   portal serve --addr :8080 --dir <dir>
#   portal mcp            (stdio JSON-RPC, no network)
#
# The final stage is `scratch`: no shell, no libc, no package manager. Every
# stage that needs one is discarded, so the published image is the static
# binary plus the compiled site and nothing else.

ARG GO_VERSION=1.24
ARG ALPINE_VERSION=3.21

# ---------------------------------------------------------------------------
# stage 1 — builder: static Go binary
# ---------------------------------------------------------------------------
FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /src

# Fully static: CGO off, no libc, so the binary executes in scratch.
ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOFLAGS=-mod=readonly

# Dependency layer first so source edits do not re-download modules.
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/

RUN go build \
        -trimpath \
        -buildvcs=false \
        -ldflags="-s -w" \
        -o /out/portal ./cmd/portal

# ---------------------------------------------------------------------------
# stage 2 — site: compile the corpus with the freshly built binary
# ---------------------------------------------------------------------------
FROM alpine:${ALPINE_VERSION} AS site

WORKDIR /corpus

COPY --from=builder /out/portal /usr/local/bin/portal

# Corpus: markdown docs plus the shared static shell the compiler references.
COPY docs/ ./docs/
COPY index.html style.css app.js ./
COPY sample-chart.svg sample-figure.jpg ./

RUN portal build --source /corpus --output /out/site \
 && test -f /out/site/index.html

# ---------------------------------------------------------------------------
# stage 3 — runtime: scratch
# ---------------------------------------------------------------------------
FROM scratch

ARG VERSION=dev
ARG REVISION=unknown

LABEL org.opencontainers.image.title="research-portal-studio" \
      org.opencontainers.image.description="Deterministic markdown-to-HTML research portal compiler and static server" \
      org.opencontainers.image.source="https://github.com/research-portal-studio/portal" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.licenses="MIT"

# Root CA bundle: the only file the Go stdlib expects at a well-known path.
# Kept because scratch images otherwise fail silently on any outbound TLS call.
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt

COPY --from=builder /out/portal /portal
COPY --from=site /out/site /site

ENV PORTAL_ADDR=:8080 \
    PORTAL_SITE=/site

# Non-root by uid: scratch has no /etc/passwd. 65532 is the distroless
# nonroot uid, chosen so operators have one number to reuse.
USER 65532:65532

EXPOSE 8080

# Standing static server by default. `docker run <image> mcp` reuses the same
# binary as a stdio MCP endpoint for agent clients.
ENTRYPOINT ["/portal"]
CMD ["serve", "--addr", ":8080", "--dir", "/site"]
