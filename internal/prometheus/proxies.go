package prometheus

import (
	"github.com/m4ex/mihomo-exporter/internal/collector"
	"github.com/prometheus/client_golang/prometheus"
)

type proxyExporter struct {
	monitor *collector.ProxyMonitor
	desc    map[string]*prometheus.Desc
}

func NewProxyExporter(m *collector.ProxyMonitor) prometheus.Collector {
	e := &proxyExporter{monitor: m, desc: make(map[string]*prometheus.Desc)}
	add := func(name, help string, labels ...string) {
		e.desc[name] = prometheus.NewDesc("mihomo_proxy_"+name, help, labels, nil)
	}
	add("collector_up", "Whether the last proxy poll succeeded.")
	add("collector_errors_total", "Failed proxy polls.")
	add("collector_last_success_timestamp_seconds", "Unix time of the last successful proxy poll, or zero.")
	add("group_info", "Discovered proxy group.", "group", "type")
	add("group_selected", "Whether this direct member is selected for new connections.", "group", "proxy")
	add("alive", "General availability reported after a check.", "proxy")
	add("delay_seconds", "Delay of the latest check if successful.", "proxy")
	add("last_check_timestamp_seconds", "Unix time of the latest check attempt.", "proxy")
	add("group_member_alive", "Availability for the group's test URL.", "group", "proxy")
	add("group_member_delay_seconds", "Delay of the latest group URL check if successful.", "group", "proxy")
	return e
}

func (e *proxyExporter) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range e.desc {
		ch <- d
	}
}

func binaryValue(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func (e *proxyExporter) Collect(ch chan<- prometheus.Metric) {
	s := e.monitor.Snapshot()
	gauge := func(key string, value float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(e.desc[key], prometheus.GaugeValue, value, labels...)
	}
	gauge("collector_up", binaryValue(s.Up))
	gauge("collector_last_success_timestamp_seconds", float64(s.LastSuccess))
	ch <- prometheus.MustNewConstMetric(e.desc["collector_errors_total"], prometheus.CounterValue, float64(s.Errors))
	for _, g := range s.Groups {
		gauge("group_info", 1, g.Name, g.Type)
		for _, member := range g.Members {
			gauge("group_selected", binaryValue(member == g.Selected), g.Name, member)
		}
	}
	for _, c := range s.Checks {
		if c.Group != "" {
			gauge("group_member_alive", binaryValue(c.Alive), c.Group, c.Proxy)
			if c.DelaySeconds > 0 {
				gauge("group_member_delay_seconds", c.DelaySeconds, c.Group, c.Proxy)
			}
			continue
		}
		gauge("alive", binaryValue(c.Alive), c.Proxy)
		if c.DelaySeconds > 0 {
			gauge("delay_seconds", c.DelaySeconds, c.Proxy)
		}
		if c.Timestamp > 0 {
			gauge("last_check_timestamp_seconds", c.Timestamp, c.Proxy)
		}
	}
}
