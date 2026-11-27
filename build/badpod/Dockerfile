FROM golang:1.27 AS go-build

WORKDIR /app

# Download Go modules first so this layer is cached across code changes
COPY go.mod go.sum ./
RUN go mod download

# Copy backend code
COPY . ./

# Build, stamping the version (scripts/deploy.sh and CI pass git describe)
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags "-X github.com/PhilBoutros/badpod/internal/version.Version=${VERSION}" \
    -o badpod ./cmd/badpod
RUN go test -v ./...

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=go-build /app/badpod ./badpod

EXPOSE 8088

# Run
CMD ["./badpod"]