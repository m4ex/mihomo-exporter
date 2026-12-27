package mihomo

import (
	"context"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/prometheus/client_golang/prometheus"
)

type LogStream struct {
	Registry   *prometheus.Registry
	hosts      map[string]bool
	up, last   prometheus.Gauge
	reconnects prometheus.Counter
	messages   *prometheus.CounterVec
	dials      *prometheus.CounterVec
}

func NewLogStream(hosts string) *LogStream {
	s := &LogStream{
		Registry: prometheus.NewRegistry(),
		hosts:    make(map[string]bool),
		up: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "mihomo_log_stream_up", Help: "Whether the log WebSocket is connected.",
		}),
		last: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "mihomo_log_stream_last_message_timestamp_seconds", Help: "Last warning or error receipt time, or zero.",
		}),
		reconnects: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "mihomo_log_stream_reconnects_total", Help: "Successful subscriptions after the first.",
		}),
		messages: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mihomo_log_messages_total", Help: "Received warnings and errors.",
		}, []string{"level"}),
		dials: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mihomo_dial_errors_total", Help: "Received TCP and UDP dial failure messages.",
		}, []string{"reason", "route", "target"}),
	}
	for _, host := range strings.Fields(hosts) {
		s.hosts[normalizeHost(host)] = true
	}
	s.Registry.MustRegister(s.up, s.last, s.reconnects, s.messages, s.dials)
	return s
}

func (s *LogStream) initializeCounters() {
	s.messages.WithLabelValues("warning")
	s.messages.WithLabelValues("error")
	for _, rule := range reasons {
		for _, route := range []string{"DIRECT", "PROXY", "unknown"} {
			for _, target := range []string{"vps", "other", "unknown"} {
				s.dials.WithLabelValues(rule.name, route, target)
			}
		}
	}
}

func (s *LogStream) Run(ctx context.Context, client *Client, logger *slog.Logger, initial time.Duration) {
	subscribed := false
	Reconnect(ctx, logger, "logs", initial, func(ready func()) error {
		connected := false
		err := client.stream(ctx, "/logs", url.Values{"level": {"warning"}}, func(conn *websocket.Conn) error {
			if !connected {
				connected = true
				ready()
				conn.SetReadLimit(64 << 10)
				if subscribed {
					s.reconnects.Inc()
				} else {
					s.initializeCounters()
					subscribed = true
				}
				s.up.Set(1)
			}
			var event struct{ Type, Payload string }
			if err := wsjson.Read(ctx, conn, &event); err != nil {
				return err
			}
			s.observe(event.Type, event.Payload)
			return nil
		})
		s.up.Set(0)
		return err
	})
}

func retryDelay(initial, previous, uptime time.Duration) time.Duration {
	const limit = 30 * time.Second
	if previous == 0 || uptime >= limit {
		return min(initial, limit)
	}
	return min(previous*2, limit)
}

func Reconnect(ctx context.Context, logger *slog.Logger, name string, initial time.Duration, stream func(func()) error) {
	var delay time.Duration
	for ctx.Err() == nil {
		var connected time.Time
		err := stream(func() {
			if connected.IsZero() {
				connected = time.Now()
			}
		})
		if ctx.Err() != nil {
			return
		}
		var uptime time.Duration
		if !connected.IsZero() {
			uptime = time.Since(connected)
		}
		delay = retryDelay(initial, delay, uptime)
		// WebSocket errors may contain peer-supplied text.
		if err != nil {
			logger.Warn("stream disconnected", "stream", name, "retry", delay)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (s *LogStream) observe(level, payload string) {
	if level != "warning" && level != "error" {
		return
	}
	s.last.SetToCurrentTime()
	s.messages.WithLabelValues(level).Inc()
	if reason, route, target := s.classify(payload); reason != "" {
		s.dials.WithLabelValues(reason, route, target).Inc()
	}
}

// First match wins, including for nested or multiline errors.
var reasons = []struct {
	name  string
	terms []string
}{
	{"context_canceled", []string{"context canceled", "context cancelled"}},
	{"dns_error", []string{"lookup ", "no such host", "dns ", "dns:", "resolve failed", "resolve ip error", "couldn't find ip"}},
	{"tls_error", []string{"tls:", "tls handshake", "x509:", "certificate verification"}},
	{"connection_refused", []string{"connection refused"}},
	{"connection_reset", []string{"connection reset"}},
	{"network_unreachable", []string{"network is unreachable", "network unreachable", "no route to host", "host is unreachable"}},
	{"timeout", []string{"timeout", "timed out", "deadline exceeded"}},
	{"other", nil},
}

func (s *LogStream) classify(line string) (string, string, string) {
	proto, body, dial := strings.Cut(line, " dial ")
	from, to, arrow := strings.Cut(body, " --> ")
	dest, cause, failure := strings.Cut(to, " error: ")
	if !dial || (proto != "[TCP]" && proto != "[UDP]") || !arrow || !failure || dest == "" || cause == "" {
		return "", "", ""
	}
	group, _, matched := strings.Cut(from, " (match ")
	if !matched {
		i := strings.LastIndexByte(from, ' ')
		if i <= 0 {
			return "", "", ""
		}
		group = from[:i]
	}
	route := "unknown"
	if group == "DIRECT" || group == "PROXY" {
		route = group
	}
	target, detail := s.endpoint(route, cause)
	detail = strings.ToLower(detail)
	for _, rule := range reasons {
		for _, term := range rule.terms {
			if strings.Contains(detail, term) {
				return rule.name, route, target
			}
		}
	}
	return "other", route, target
}

func normalizeHost(host string) string {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Unmap().String()
	}
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

func dialAddress(text string) (string, string, bool) {
	proto, rest, _ := strings.Cut(text, " ")
	switch proto {
	case "tcp", "tcp4", "tcp6", "udp", "udp4", "udp6":
		return strings.Cut(rest, ": ")
	}
	return "", "", false
}

func parseAddress(addr string) (string, uint64) {
	host, port, err := net.SplitHostPort(addr)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || n == 0 || strings.ContainsAny(host, " \t\r\n/") {
		return "", 0
	}
	return normalizeHost(host), n
}

// Only an adapter error identifies a proxy. A bare dial may be the request itself.
func (s *LogStream) endpoint(route, cause string) (string, string) {
	addr, detail, adapter := strings.Cut(cause, " connect error: ")
	if !adapter {
		rest, found := strings.CutPrefix(cause, "dial ")
		if !found {
			return "unknown", cause
		}
		addr, detail, _ = dialAddress(rest)
	}
	host, port := parseAddress(addr)
	if host == "" || detail == "" {
		return "unknown", cause
	}
	if strings.Contains(detail, " connect error: ") || strings.ContainsAny(detail, "\r\n") {
		return "unknown", detail
	}
	if _, rest, found := strings.Cut(detail, "dial "); found {
		inner, tail, ok := dialAddress(rest)
		nested, nestedPort := parseAddress(inner)
		if !ok || nested == "" || nestedPort != port || strings.Contains(tail, "dial ") {
			return "unknown", detail
		}
		if nested != host && !(s.hosts[host] && s.hosts[nested]) {
			return "unknown", detail
		}
	}
	if route == "DIRECT" {
		return "other", detail
	}
	if !adapter || len(s.hosts) == 0 {
		return "unknown", detail
	}
	if s.hosts[host] {
		return "vps", detail
	}
	return "other", detail
}
