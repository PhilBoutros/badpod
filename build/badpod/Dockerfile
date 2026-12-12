# The build stages run on the build machine's own platform and cross-compile
# for the target (TARGETOS/TARGETARCH, set by BuildKit), so a multi-platform
# build needs no emulation. Nothing in them may assume it runs on the target.
FROM --platform=$BUILDPLATFORM golang:1.27 AS go-build

WORKDIR /app

# Download Go modules first so this layer is cached across code changes
COPY go.mod go.sum ./
RUN go mod download

# Copy only what BadPod is built from, so other changes don't rebuild it.
# Anything new it imports from outside these folders must be added here.
COPY cmd/badpod ./cmd/badpod
COPY internal/badpod ./internal/badpod
COPY internal/version ./internal/version

# The cache mount keeps compiled packages between builds. Test before the
# version is set, so a new version alone doesn't rerun the tests.
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go test ./cmd/badpod/... ./internal/...

# Build, stamping the version (scripts/deploy.sh and CI pass git describe)
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -ldflags "-X github.com/PhilBoutros/badpod/internal/version.Version=${VERSION}" \
    -o badpod ./cmd/badpod

FROM gcr.io/distroless/static-debian13:nonroot

COPY --from=go-build /app/badpod ./badpod

EXPOSE 8088

# Run
CMD ["./badpod"]