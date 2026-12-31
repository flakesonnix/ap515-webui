# ap515-webui — container image
#
# Build:
#   docker build --build-arg VERSION=0.1.0 -t ap515-webui .
#
# Run (real AP — secrets/config injected at runtime via --env-file,
# never baked into the image and never passed as --build-arg):
#   docker run --rm --name ap515-webui \
#     -p 127.0.0.1:8915:8915 \
#     --env-file ./ap515-webui.env \
#     -v ap515-state:/state \
#     ap515-webui
#   # Bind the published port to host loopback only; do not publish on WAN.
#   # /state must be a writable volume usable by the nonroot user (65534);
#   # for a bind mount, chown the host directory accordingly first.
#
# Mock demo (no AP required):
#   docker run --rm -p 127.0.0.1:8915:8915 -e AP515_MOCK=1 \
#     -v ap515-state:/state ap515-webui
#
# Secrets (AP515_TOKEN, AP515_ADMIN_PASSWORD, AP515_RADIUS_SECRET,
# AP515_PSK_*, AP515_AP_URL, ...) come from --env-file at run time; see
# examples/ap515-webui.env.example. Probe from the host instead of an
# in-container HEALTHCHECK (see note in runtime stage):
#   curl -fsS http://127.0.0.1:8915/healthz

# ---- builder ----
FROM golang:1.24-alpine AS builder

ARG VERSION

WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/flakesonnix/ap515-webui/internal/server.Version=${VERSION:-0.1.0}" -o /ap515-webui ./cmd/ap515-webui

# ---- runtime ----
# distroless static nonroot over scratch: static binary (CGO_ENABLED=0)
# plus a nonroot user identity, with no shell/package manager to abuse.
FROM gcr.io/distroless/static-debian12:nonroot AS runtime

COPY --from=builder /ap515-webui /ap515-webui

# AP515_LISTEN overrides the app's loopback default (127.0.0.1:8915) so
# Docker port mapping can reach the server inside the container. Publish
# the port on host loopback only (e.g. -p 127.0.0.1:8915:8915); do not
# publish this port on WAN.
ENV AP515_STATE_DIR=/state AP515_LISTEN=0.0.0.0:8915

# State must persist on a writable volume (writable by the nonroot user);
# inject all secrets/config at run time via --env-file, never at build.
VOLUME ["/state"]
EXPOSE 8915
ENTRYPOINT ["/ap515-webui"]

# No HEALTHCHECK: distroless static has no shell/curl/wget to probe with.
# Use an external probe of /healthz instead, e.g. from the host:
#   curl -fsS http://127.0.0.1:8915/healthz
