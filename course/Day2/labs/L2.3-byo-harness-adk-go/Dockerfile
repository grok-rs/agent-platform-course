# UNTESTED draft 2026-11-15 — kagent v1.0.1 / agentgateway v1.7.0 (GA candidate, pending approval)
#
# Build:  docker buildx build --build-context kagent=$KAGENT_SRC --platform linux/amd64 ... (see build-push.sh)
#   KAGENT_SRC = a checkout of kagent tag v1.0.1; the Go module ./go in it is the replace target in go.mod.
# Base images are pinned by digest (golang re-read 2026-12-09 for Go 1.27.5; distroless read 2026-11-15):
#   golang:1.27.5                  sha256:6db9523eb7ed8157357b9730693b4f860d7b087b22b3beda68c31f222a90f3c4
#   gcr.io/distroless/static:nonroot sha256:aafe993665bf6200db38a02c11a9351e782a84b6a45e7f33b6695638c88e3931
# The digests are the multi-arch index digests; re-read them if you rebuild later.
# The build stage runs on the builder's own platform and cross-compiles with GOARCH (no QEMU for the compile).
FROM --platform=$BUILDPLATFORM golang:1.27.5@sha256:6db9523eb7ed8157357b9730693b4f860d7b087b22b3beda68c31f222a90f3c4 AS build
WORKDIR /src
# go.mod has "replace github.com/kagent-dev/kagent/go => ../_kagent/go", so keep that relative layout.
COPY --from=kagent /go /src/_kagent/go
WORKDIR /src/byo
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/day2-adk-byo .

FROM gcr.io/distroless/static:nonroot@sha256:aafe993665bf6200db38a02c11a9351e782a84b6a45e7f33b6695638c88e3931
# Not nonroot-only: the bootstrap step writes /config and /data; [UNVERIFIED] which uid the BYO workload
# runs as under Substrate. Run as root inside the sandbox until a test says otherwise.
USER 0:0
COPY --from=build /out/day2-adk-byo /day2-adk-byo
ENTRYPOINT ["/day2-adk-byo"]
