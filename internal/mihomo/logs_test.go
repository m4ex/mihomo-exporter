package mihomo

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const dial = "[TCP] dial PROXY (match RuleSet/test) 192.0.2.1:123 --> site.test:443 error: "
const canceled = dial + "vpn.test:443 connect error: context canceled"

func TestClassify(t *testing.T) {
	t.Parallel()
	s := NewLogStream("VPN.TEST. 192.0.2.2 2001:db8::1")
	for _, tc := range []struct{ line, reason, route, target string }{
		{canceled, "context_canceled", "PROXY", "vps"},
		{"[TCP] dial DIRECT src --> 192.0.2.2:443 error: dial tcp 192.0.2.2:443: i/o timeout", "timeout", "DIRECT", "other"},
		{dial + "dial tcp 192.0.2.2:443: i/o timeout", "timeout", "PROXY", "unknown"},
		{dial + "192.0.2.2:443 connect error: dial tcp 192.0.2.3:443: i/o timeout", "timeout", "PROXY", "unknown"},
		{dial + "vpn.test:443 connect error: dial tcp 192.0.2.2:80: i/o timeout", "timeout", "PROXY", "unknown"},
		{dial + "vpn.test:443 connect error: dial tcp6 [2001:db8::1]:443: i/o timeout", "timeout", "PROXY", "vps"},
		{dial + "192.0.2.2:443 connect error: dial tcp 192.0.2.2:443: connect: connection refused", "connection_refused", "PROXY", "vps"},
		{dial + "[2001:db8:0::1]:443 connect error: i/o timeout", "timeout", "PROXY", "vps"},
		{dial + "notvpn.test:443 connect error: net/http: TLS handshake timeout", "tls_error", "PROXY", "other"},
		{dial + "lookup vpn.test on 192.0.2.3:53: i/o timeout", "dns_error", "PROXY", "unknown"},
		{dial + "vpn.test:443 connect error: timeout\nother.test:80 connect error: timeout", "timeout", "PROXY", "unknown"},
		{"[UDP] dial DIRECT src --> dst:53 error: dial udp 192.0.2.3:53: network is unreachable", "network_unreachable", "DIRECT", "other"},
		{"[TCP] dial custom group src --> vpn.test:443 error: connection reset by peer", "connection_reset", "unknown", "unknown"},
		{dial + "something new", "other", "PROXY", "unknown"},
		{"[UDP] DoSniff error: timeout", "", "", ""},
		{"[TCP] dial malformed error: timeout", "", "", ""},
		{"unrelated warning", "", "", ""},
	} {
		r, g, h := s.classify(tc.line)
		if r != tc.reason || g != tc.route || h != tc.target {
			t.Errorf("%q: got %s/%s/%s", tc.line, r, g, h)
		}
	}
	if _, _, target := NewLogStream("").classify(canceled); target != "unknown" {
		t.Fatal(target)
	}
}

func TestRetryDelay(t *testing.T) {
	t.Parallel()
	var delay time.Duration
	for _, seconds := range []time.Duration{1, 2, 4, 8, 16, 30, 30} {
		delay = retryDelay(time.Second, delay, 29*time.Second)
		if delay != seconds*time.Second {
			t.Fatalf("got %s, want %s", delay, seconds*time.Second)
		}
	}
	if retryDelay(time.Second, delay, 30*time.Second) != time.Second || retryDelay(time.Minute, 0, 0) != 30*time.Second {
		t.Fatal("incorrect reset or initial delay cap")
	}
}

func TestLogStream(t *testing.T) {
	t.Parallel()
	for _, token := range []string{"", "wrong", "valid"} {
		t.Run("auth-"+token, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			var attempts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.RequestURI() != "/logs?level=warning" {
					t.Errorf("unexpected request: %s", r.URL.Path)
				}
				n := attempts.Add(1)
				if r.Header.Get("Authorization") != "Bearer valid" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.CloseNow()
				if n == 1 {
					if err := wsjson.Write(ctx, conn, map[string]string{"type": "warning", "payload": canceled}); err != nil {
						t.Error(err)
					}
					return
				}
				<-ctx.Done()
			}))
			defer server.Close()
			client := NewClient(server.URL, token, time.Second)
			defer client.Close()
			s := NewLogStream("vpn.test")
			done := make(chan struct{})
			go func() {
				defer close(done)
				s.Run(ctx, client, slog.Default(), 50*time.Millisecond)
			}()
			handler := promhttp.HandlerFor(s.Registry, promhttp.HandlerOpts{})
			for {
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
				text := w.Body.String()
				if token != "valid" && attempts.Load() >= 2 {
					if !strings.Contains(text, "mihomo_log_stream_up 0") || strings.Contains(text, "mihomo_dial_errors_total") {
						t.Fatal("unauthorized stream reported data")
					}
					break
				}
				if strings.Contains(text, "mihomo_log_stream_reconnects_total 1") && strings.Contains(text, "mihomo_log_stream_up 1") {
					if token != "valid" || strings.Count(text, "mihomo_dial_errors_total{") != 72 ||
						!strings.Contains(text, `mihomo_log_messages_total{level="warning"} 1`) ||
						!strings.Contains(text, `mihomo_dial_errors_total{reason="context_canceled",route="PROXY",target="vps"} 1`) {
						t.Fatal("unexpected counters after reconnect")
					}
					break
				}
				if ctx.Err() != nil {
					t.Fatal("no retry")
				}
				time.Sleep(20 * time.Millisecond)
			}
			cancel()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("worker did not stop")
			}
		})
	}
}

func BenchmarkObserveLog(b *testing.B) {
	s := NewLogStream("vpn.test")
	s.initializeCounters()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.observe("warning", canceled)
	}
}
