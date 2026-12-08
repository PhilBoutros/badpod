package telemetry

import (
	"os"
	"testing"

	"go.opentelemetry.io/otel"
)

// The tests stop exporters mid-export and point them at closed ports on
// purpose, so the SDK's default printing of every error is only noise.
func TestMain(m *testing.M) {
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) {}))
	os.Exit(m.Run())
}
