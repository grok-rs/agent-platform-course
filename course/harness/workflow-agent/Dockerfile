# kagent v1.0.1 / ADK Go v2.9.1, Go 1.27.5 (bumped 2026-12-09; the image that ran on kind on 2026-12-07 used ADK v2.9.0 and Go 1.27.3).
#
# Build:  see build-push.sh (docker buildx build --build-context kagent=$KAGENT_SRC ...)
#   KAGENT_SRC = a checkout of kagent tag v1.0.1; its ./go module is the replace target in go.mod.
# Base images are pinned by digest, the same ones course/Day2/labs/L2.3-byo-harness-adk-go uses
# (golang re-read 2026-12-09 for Go 1.27.5, distroless 2026-11-15; they are multi-arch index digests, re-read them if you rebuild later):
#   golang:1.27.5                    sha256:6db9523eb7ed8157357b9730693b4f860d7b087b22b3beda68c31f222a90f3c4
#   gcr.io/distroless/static:nonroot sha256:aafe993665bf6200db38a02c11a9351e782a84b6a45e7f33b6695638c88e3931
# The build stage runs on the builder's own platform and cross-compiles with GOARCH (no QEMU for the compile).
FROM --platform=$BUILDPLATFORM golang:1.27.5@sha256:6db9523eb7ed8157357b9730693b4f860d7b087b22b3beda68c31f222a90f3c4 AS build
WORKDIR /src/workflow-agent
# go.mod has "replace github.com/kagent-dev/kagent/go => ./_kagent/go".
COPY --from=kagent /go ./_kagent/go
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/workflow-agent ./cmd/workflow-agent

FROM gcr.io/distroless/static:nonroot@sha256:aafe993665bf6200db38a02c11a9351e782a84b6a45e7f33b6695638c88e3931
# Not nonroot-only: the bootstrap step writes /config and /data; [UNVERIFIED] which uid the BYO workload
# runs as under Substrate. Run as root inside the sandbox until a test says otherwise (as L2.3 does).
USER 0:0
COPY --from=build /out/workflow-agent /workflow-agent
# Every example document ships in the image, so WORKFLOW_DOCUMENT=/etc/workflow/examples/<file> picks one
# without a rebuild.
COPY examples /etc/workflow/examples
# The document baked at build time: the fallback when no other channel delivers one (see README, "How the document gets in").
# Override the build argument to bake your own, a path inside this build context.
ARG WORKFLOW_DOCUMENT=examples/llm-router.yaml
COPY ${WORKFLOW_DOCUMENT} /etc/workflow/agent-system.yaml
ENTRYPOINT ["/workflow-agent"]
