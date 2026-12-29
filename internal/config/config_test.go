package config

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"strings"
	"testing"
	"time"
)

func environment(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) { value, ok := values[key]; return value, ok }
}

func TestDefaultsAndPrecedence(t *testing.T) {
	c, _, err := Parse(nil, environment(nil), io.Discard)
	if err != nil || c != Defaults() {
		t.Fatalf("defaults: %+v %v", c, err)
	}
	c, _, err = Parse([]string{"--connection-interval=2s", "--mihomo-secret=cli", "--mihomo-collect-logs", "--mihomo-vps-hosts=vpn.test"}, environment(map[string]string{
		"CONNECTION_INTERVAL": "3s", "MIHOMO_SECRET": "", "MIHOMO_COLLECT_LOGS": "0",
	}), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.Mihomo.ConnectionInterval != 3*time.Second || c.Mihomo.Secret != "" || c.CollectLogs || c.VPSHosts != "vpn.test" || !c.EnableClients {
		t.Fatalf("incorrect precedence: %+v", c)
	}
}

func TestInvalidInputs(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		env  map[string]string
	}{
		{"unknown flag", []string{"--unknown"}, nil},
		{"positional", []string{"unexpected"}, nil},
		{"bad duration", nil, map[string]string{"HTTP_TIMEOUT": "oops"}},
		{"bad bool", nil, map[string]string{"MIHOMO_COLLECT_LOGS": "maybe"}},
		{"disabled clients", []string{"--enable-clients=false", "--enable-client-proxy"}, nil},
		{"sub millisecond", []string{"--connection-interval=1us"}, nil},
		{"fractional millisecond", []string{"--connection-interval=1500us"}, nil},
		{"negative duration", []string{"--reconnect-interval=-1s"}, nil},
		{"zero proxy interval", []string{"--mihomo-proxy-poll-interval=0"}, nil},
		{"bad proxy switch", nil, map[string]string{"MIHOMO_COLLECT_PROXIES": "maybe"}},
		{"no outputs", []string{"--output-prometheus=false"}, nil},
		{"bad URL", []string{"--mihomo-url=ftp://localhost"}, nil},
		{"bad listen", []string{"--prometheus-listen=localhost"}, nil},
		{"bad port", []string{"--prometheus-listen=:99999"}, nil},
		{"bad level", []string{"--log-level=trace"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := Parse(tt.args, environment(tt.env), io.Discard); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestProxyOptions(t *testing.T) {
	if Defaults().CollectProxies || Defaults().ProxyPollInterval != 15*time.Second {
		t.Fatal("unexpected proxy defaults")
	}
	args := []string{"--mihomo-collect-proxies", "--mihomo-proxy-poll-interval=2s"}
	c, _, err := Parse(args, environment(nil), io.Discard)
	if err != nil || !c.CollectProxies || c.ProxyPollInterval != 2*time.Second {
		t.Fatalf("flags: %+v %v", c, err)
	}
	c, _, err = Parse(args, environment(map[string]string{
		"MIHOMO_COLLECT_PROXIES": "false", "MIHOMO_PROXY_POLL_INTERVAL": "3s",
	}), io.Discard)
	if err != nil || c.CollectProxies || c.ProxyPollInterval != 3*time.Second {
		t.Fatalf("environment: %+v %v", c, err)
	}
}

func TestHelpAndVersionIgnoreEnvironment(t *testing.T) {
	env := environment(map[string]string{"MIHOMO_SECRET": "hidden-secret", "HTTP_TIMEOUT": "invalid"})
	var output bytes.Buffer
	if _, _, err := Parse([]string{"--help"}, env, &output); !errors.Is(err, flag.ErrHelp) {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "hidden-secret") {
		t.Fatal("help exposed secret")
	}
	if _, version, err := Parse([]string{"--version"}, env, io.Discard); err != nil || !version {
		t.Fatalf("version=%v err=%v", version, err)
	}
}
