package mihomo

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProxyResponseLimitsAndPrivacy(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/large/proxies":
			io.WriteString(w, `{"proxies":{}}`)
			padding := strings.Repeat(" ", 4096)
			for i := 0; i < maxProxyBody/len(padding); i++ {
				if _, err := io.WriteString(w, padding); err != nil {
					return
				}
			}
		case "/invalid/proxies":
			io.WriteString(w, `{"proxies":{"private":{"history":[{"time":"private-value"}]}}}`)
		default:
			w.WriteHeader(403)
			io.WriteString(w, "private response")
		}
	}))
	defer server.Close()
	for _, path := range []string{"/large", "/invalid", "/private"} {
		client := NewClient(server.URL+path, "private", 5*time.Second)
		_, err := client.Proxies(context.Background())
		client.Close()
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("%s: expected sanitized error, got %v", path, err)
		}
	}
}
