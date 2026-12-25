# The manager is compiled on the platform of the computer that builds, for the platform of the nodes: an image for
# x86_64 nodes built on an Apple Silicon laptop needs no emulation.
FROM --platform=$BUILDPLATFORM golang:1.24 AS build
ARG TARGETOS
ARG TARGETARCH
# Where Go gets its modules. On a network that cannot reach proxy.golang.org, build with:
#   make docker-build IMG=<image> BUILD_ARGS="--build-arg GOPROXY=direct"
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=$GOPROXY

WORKDIR /workspace
# The modules first, in a layer of their own: a change of the code does not download them again.
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ cmd/
COPY api/ api/
COPY internal/ internal/
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -o manager cmd/main.go

# https://github.com/GoogleContainerTools/distroless
FROM gcr.io/distroless/static:nonroot
WORKDIR /
COPY --from=build /workspace/manager .
USER 65532:65532

ENTRYPOINT ["/manager"]
