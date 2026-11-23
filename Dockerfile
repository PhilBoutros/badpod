FROM golang:1.22 AS go-build

WORKDIR /app

# Copy backend code
COPY . ./

# Download Go modules
RUN go mod download

# Build
RUN CGO_ENABLED=1 GOOS=linux go build -o badpod
RUN go test -v ./...

FROM gcr.io/distroless/base-debian12:nonroot

COPY --from=go-build /app/badpod ./badpod

EXPOSE 8088

# Run
CMD ["./badpod"]