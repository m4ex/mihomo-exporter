package prometheus

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/m4ex/mihomo-exporter/internal/collector"
	"github.com/m4ex/mihomo-exporter/internal/mihomo"
	prom "github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/common/expfmt"
)

func gather(t *testing.T, r *prom.Registry) string {
	t.Helper()
	families, err := r.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range families {
		if _, err := expfmt.MetricFamilyToText(&b, f); err != nil {
			t.Fatal(err)
		}
	}
	return b.String()
}

func expect(t *testing.T, text string, lines ...string) {
	t.Helper()
	for _, line := range lines {
		if !strings.Contains(text, "\n"+"mihomo_proxy_"+line+"\n") {
			t.Errorf("missing %q in\n%s", line, text)
		}
	}
}

func absent(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(text, part) {
			t.Errorf("unexpected %q in\n%s", part, text)
		}
	}
}

func TestProxyPollAndScrape(t *testing.T) {
	var body atomic.Value
	var status, calls atomic.Int32
	status.Store(200)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.RequestURI != "/base/proxies" || r.Header.Get("Authorization") != "Bearer private" {
			t.Error("unexpected request or authorization")
		}
		w.WriteHeader(int(status.Load()))
		fmt.Fprint(w, body.Load())
	}))
	defer server.Close()
	client := mihomo.NewClient(server.URL+"/base/", "private", time.Second)
	defer client.Close()
	m := &collector.ProxyMonitor{}
	r := prom.NewRegistry()
	r.MustRegister(NewExporter(collector.New(false), false, "test", "test"))
	absent(t, gather(t, r), "mihomo_proxy_collector_")
	r.MustRegister(NewProxyExporter(m))
	expect(t, gather(t, r), "collector_up 0", "collector_last_success_timestamp_seconds 0", "collector_errors_total 0")
	poll := func(json string, success bool) string {
		t.Helper()
		body.Store(json)
		before := calls.Load()
		err := m.Poll(context.Background(), client)
		if (err == nil) != success {
			t.Fatalf("expected success=%v; err=%v", success, err)
		}
		text := gather(t, r)
		if calls.Load() != before+1 || !strings.Contains(text, "mihomo_upload_bytes_total 0") {
			t.Fatal("unexpected request count or missing traffic metrics")
		}
		return text
	}
	for _, step := range []struct {
		now  string
		a, b bool
	}{
		{"A", true, true}, {"B", false, true}, {"A", true, true}, {"A", false, false},
	} {
		profile := func(name string, alive bool) string {
			delay := 0
			if alive {
				delay = 245
			}
			state := fmt.Sprintf(`"alive":%t,"history":[{"delay":99},{"time":"1970-01-01T00:01:00.500Z","delay":%d}]`, alive, delay)
			return fmt.Sprintf(`{"name":%q,"type":"Any","extra":{"secret-check":{%s}},%s}`, name, state, state)
		}
		text := poll(fmt.Sprintf(`{"proxies":{
			"F":{"name":"F","type":"Fallback","now":"%s","all":["A","B"],"testUrl":"secret-check"},
			"A":%s,"B":%s
		}}`, step.now, profile("A", step.a), profile("B", step.b)), true)
		expect(t, text, `group_info{group="F",type="Fallback"} 1`, "collector_up 1")
		for name, alive := range map[string]bool{"A": step.a, "B": step.b} {
			label := `proxy="` + name + `"}`
			pair := `{group="F",` + label
			expect(t, text, fmt.Sprintf("group_selected%s %.0f", pair, binaryValue(name == step.now)),
				fmt.Sprintf("alive{%s %.0f", label, binaryValue(alive)),
				fmt.Sprintf("group_member_alive%s %.0f", pair, binaryValue(alive)),
				"last_check_timestamp_seconds{"+label+" 60.5")
			if alive {
				expect(t, text, "delay_seconds{"+label+" 0.245", "group_member_delay_seconds"+pair+" 0.245")
			} else {
				absent(t, text, "delay_seconds{"+label, "delay_seconds"+pair)
			}
		}
	}

	const groups = `{"proxies":{
		"外\"\\":{"type":"Selector","now":"Fast","all":["Fast","Fast","provider-only"]},
		"Fast":{"type":"URLTest","now":"新","all":["新","unchecked"],"testUrl":"private-one"},
		"LB":{"type":"LoadBalance","now":"新","all":["新"],"testUrl":"private-two"},
		"Unknown":{"type":"Fallback","all":["新"],"testUrl":"private-other"},
		"unchecked":{"type":"Custom","alive":true,"history":[]},
		"新":{"type":"Custom","alive":true,"history":[{"delay":11}],"uuid":"private-id",
			"extra":{"private-one":{"alive":false,"history":[{"delay":0}]},"private-two":{"alive":true,"history":[{"delay":51}]}}},
		"https://private":{"type":"Selector"},"id-12345678-1234-1234-1234-123456789abc":{"type":"Selector"}
	}}`
	text := poll(groups, true)
	expect(t, text, `group_selected{group="外\"\\",proxy="Fast"} 1`, `group_selected{group="外\"\\",proxy="provider-only"} 0`,
		`group_selected{group="Fast",proxy="新"} 1`, `group_member_alive{group="Fast",proxy="新"} 0`,
		`group_info{group="LB",type="LoadBalance"} 1`, `group_member_alive{group="LB",proxy="新"} 1`,
		`group_member_delay_seconds{group="LB",proxy="新"} 0.051`, `delay_seconds{proxy="新"} 0.011`)
	absent(t, text, "private", "12345678", "secret-check", `proxy="A"`, `group="F"`, `alive{proxy="unchecked"}`,
		`group_selected{group="LB"`, `group_selected{group="Unknown"`, `member_alive{group="Unknown"`, `member_delay_seconds{group="Fast"`)
	text = poll(`{"proxies":{"Fast":{"type":"URLTest","now":"renamed","all":["renamed"]}}}`, true)
	expect(t, text, `group_selected{group="Fast",proxy="renamed"} 1`)
	absent(t, text, "新", "unchecked", `group="LB"`)
	last := m.Snapshot().LastSuccess
	status.Store(401)
	text = poll("private", false)
	expect(t, text, "collector_up 0", "collector_errors_total 1")
	absent(t, text, "renamed", "mihomo_proxy_group_info")
	status.Store(200)
	for _, invalid := range []string{`{"proxies":`, `{}`, `{"proxies":{}}{}`} {
		poll(invalid, false)
	}
	if last == 0 || last != m.Snapshot().LastSuccess {
		t.Fatal("lost last successful poll")
	}
	expect(t, poll(groups, true), "collector_up 1", "collector_errors_total 4", `alive{proxy="新"} 1`)
	absent(t, poll(`{"proxies":{}}`, true), "mihomo_proxy_group_", "mihomo_proxy_alive")
}
