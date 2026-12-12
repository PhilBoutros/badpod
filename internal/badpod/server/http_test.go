package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestRootResponse(t *testing.T) {
	tests := []struct {
		name, config, body, contentType string
	}{
		{"default", `{}`, defaultRootResponse, contentTypeText},
		{"text", `{"general": {"rootResponse": "up"}}`, "up", contentTypeText},
		{"json", `{"general": {"rootResponse": {"ok": true}}}`, `{"ok":true}`, contentTypeJSON},
		{"array falls back", `{"general": {"rootResponse": [1]}}`, defaultRootResponse, contentTypeText},
		{"empty falls back", `{"general": {"rootResponse": ""}}`, defaultRootResponse, contentTypeText},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			viper.SetConfigType("json")
			if err := viper.ReadConfig(strings.NewReader(tt.config)); err != nil {
				t.Fatal(err)
			}
			onConfigChange()

			rec := httptest.NewRecorder()
			handleRoot(rec, httptest.NewRequest("GET", "/", nil))
			if got := rec.Body.String(); got != tt.body {
				t.Errorf("body %q, want %q", got, tt.body)
			}
			if got := rec.Header().Get("Content-Type"); got != tt.contentType {
				t.Errorf("Content-Type %q, want %q", got, tt.contentType)
			}
		})
	}
}
