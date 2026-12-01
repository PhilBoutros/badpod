FROM node:24-alpine AS web-build

WORKDIR /web

# Install dependencies first so this layer is cached across frontend changes
COPY web/dashboard/package.json web/dashboard/package-lock.json ./
RUN npm ci

COPY web/dashboard/ ./
RUN npm run check && npm run build

FROM golang:1.27 AS go-build

WORKDIR /app

# Download Go modules first so this layer is cached across code changes
COPY go.mod go.sum ./
RUN go mod download

# Copy only what the dashboard is built from, so other changes don't rebuild
# it. From BadPod it uses just the event types. Anything new it imports from
# outside these folders must be added here.
COPY internal/version ./internal/version
COPY internal/badpod/events ./internal/badpod/events
COPY internal/dashboard ./internal/dashboard

# The cache mount keeps compiled packages between builds. Test before the
# version is set, so a new version alone doesn't rerun the tests.
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go test ./internal/...

# The entry point, and the built frontend that gets embedded in the binary
COPY cmd/dashboard ./cmd/dashboard
COPY web/dashboard/embed.go ./web/dashboard/
COPY --from=web-build /web/dist ./web/dashboard/dist

# Build, stamping the version (scripts/deploy.sh and CI pass git describe)
ARG VERSION=dev
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build \
    -ldflags "-X github.com/PhilBoutros/badpod/internal/version.Version=${VERSION}" \
    -o dashboard ./cmd/dashboard

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=go-build /app/dashboard ./dashboard

EXPOSE 8090

# Run
CMD ["./dashboard"]
