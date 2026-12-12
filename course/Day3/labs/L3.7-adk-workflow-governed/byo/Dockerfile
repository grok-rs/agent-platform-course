# The workflow of ../main.go as a kagent `byo` image. Context = the lab folder; kagent = a checkout of tag v1.0.1:
#   docker buildx build -f byo/Dockerfile --build-context kagent=$KAGENT_SRC -t <registry>/l37-workflow .
# Base images: the same digests as Day 2, L2.3.
FROM --platform=$BUILDPLATFORM golang:1.27.5@sha256:6db9523eb7ed8157357b9730693b4f860d7b087b22b3beda68c31f222a90f3c4 AS build
COPY --from=kagent /go /src/_kagent/go
WORKDIR /src/byo
COPY byo/go.mod byo/go.sum ./
RUN go mod download
# offline.go stays out: platform.go has the main() of this image.
COPY main.go byo/platform.go ./
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/l37-workflow .

FROM gcr.io/distroless/static:nonroot@sha256:aafe993665bf6200db38a02c11a9351e782a84b6a45e7f33b6695638c88e3931
# Root inside the sandbox, as in L2.3: the bootstrap step writes /config and /data.
USER 0:0
COPY --from=build /out/l37-workflow /l37-workflow
ENTRYPOINT ["/l37-workflow"]
