package collector

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/m4ex/mihomo-exporter/internal/mihomo"
)

func TestProxyLimits(t *testing.T) {
	objects := make(map[string]mihomo.Proxy)
	for i := 0; i <= maxProxyObjects; i++ {
		objects[fmt.Sprint(i)] = mihomo.Proxy{Type: "Custom"}
	}
	if new(ProxySnapshot).populate(objects) == nil {
		t.Fatal("object limit not enforced")
	}
	g := mihomo.Proxy{Type: "Selector", All: make([]string, maxMemberships/2+1)}
	if new(ProxySnapshot).populate(map[string]mihomo.Proxy{"g": g, "h": g}) == nil {
		t.Fatal("membership limit not enforced across groups")
	}
}

func TestProxyTimeoutAndAutomaticRecovery(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(200)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case 2:
			http.Redirect(w, r, "/delay", http.StatusFound)
		default:
			if r.URL.Path != "/proxies" {
				t.Error("followed a redirect")
			}
			io.WriteString(w, `{"proxies":{"G":{"type":"Fallback","now":"P","all":["P"]}}}`)
		}
	}))
	defer server.Close()
	client := mihomo.NewClient(server.URL, "", 200*time.Millisecond)
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m := new(ProxyMonitor)
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.Run(ctx, client, slog.New(slog.NewTextHandler(io.Discard, nil)), 5*time.Millisecond)
	}()
	defer func() { cancel(); <-done }()
	for ctx.Err() == nil {
		s := m.Snapshot()
		if s.Up {
			if s.Errors != 2 || len(s.Groups) != 1 || s.Groups[0].Selected != "P" {
				t.Fatalf("unexpected recovered snapshot: %+v", s)
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("collector failed to recover")
}
