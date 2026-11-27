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

# Copy backend code, then the built frontend that gets embedded in the binary
COPY . ./
COPY --from=web-build /web/dist ./web/dashboard/dist

# Build, stamping the version (scripts/deploy.sh and CI pass git describe)
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags "-X github.com/PhilBoutros/badpod/internal/version.Version=${VERSION}" \
    -o dashboard ./cmd/dashboard
RUN go test ./internal/dashboard/... ./internal/badpod/events/...

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=go-build /app/dashboard ./dashboard

EXPOSE 8090

# Run
CMD ["./dashboard"]
