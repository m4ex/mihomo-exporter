package collector

import (
	"strconv"
	"testing"
	"time"

	"github.com/m4ex/mihomo-exporter/internal/mihomo"
)

func conn(id, client string, upload, download uint64, chains ...string) mihomo.Connection {
	return mihomo.Connection{ID: id, Metadata: mihomo.Metadata{SourceIP: client}, Upload: upload, Download: download, Chains: chains}
}
func observe(c *Collector, connections ...mihomo.Connection) {
	c.ObserveConnections(mihomo.ConnectionsSnapshot{Connections: connections}, time.Now())
}

func TestFirstConnectionEstablishesBaseline(t *testing.T) {
	c := New(false)
	observe(c, conn("1", "10.0.0.1", 100, 200, "HK"))
	s := c.Snapshot()
	if s.Tracked != (Bytes{}) || s.Global.Active != 1 {
		t.Fatalf("unexpected snapshot: %+v", s)
	}
}

func TestConnectionDeltaAndAggregation(t *testing.T) {
	c := New(true)
	observe(c, conn("1", "10.0.0.1", 100, 200, "HK"))
	observe(c, conn("1", "10.0.0.1", 130, 280, "HK"))
	s := c.Snapshot()
	if s.Tracked != (Bytes{30, 80}) {
		t.Fatalf("tracked = %+v", s.Tracked)
	}
	if s.Clients["10.0.0.1"] != (Aggregate{Bytes: Bytes{30, 80}, Active: 1}) {
		t.Fatalf("client = %+v", s.Clients)
	}
	if s.Proxies["HK"] != (Aggregate{Bytes: Bytes{30, 80}, Active: 1}) {
		t.Fatalf("proxy = %+v", s.Proxies)
	}
	if s.ClientProxies[Pair{"10.0.0.1", "HK"}] != (Aggregate{Bytes: Bytes{30, 80}, Active: 1}) {
		t.Fatalf("pair = %+v", s.ClientProxies)
	}
}

func TestConnectionCounterReset(t *testing.T) {
	c := New(false)
	observe(c, conn("1", "c", 100, 200, "p"))
	observe(c, conn("1", "c", 10, 20, "p"))
	observe(c, conn("1", "c", 15, 27, "p"))
	if got := c.Snapshot().Tracked; got != (Bytes{5, 7}) {
		t.Fatalf("tracked = %+v", got)
	}
}

func TestConnectionDisappeared(t *testing.T) {
	c := New(false)
	observe(c, conn("1", "c", 1, 2, "p"))
	observe(c)
	if c.Snapshot().Global.Active != 0 || len(c.connections) != 0 {
		t.Fatal("connection was not removed")
	}
	if c.Snapshot().Clients["c"].Active != 0 || c.Snapshot().Proxies["p"].Active != 0 {
		t.Fatal("active gauges were not reset")
	}
	observe(c, conn("1", "c", 50, 60, "p"))
	if c.Snapshot().Tracked != (Bytes{}) {
		t.Fatal("reappearing connection must establish a new baseline")
	}
}

func TestResolveProxyNode(t *testing.T) {
	if got := ResolveProxyNode(conn("1", "c", 0, 0, "HK", "GLOBAL")); got != "HK" {
		t.Fatalf("got %q", got)
	}
	if got := ResolveProxyNode(conn("1", "c", 0, 0)); got != "DIRECT" {
		t.Fatalf("got %q", got)
	}
	if got := ResolveProxyNode(conn("1", "c", 0, 0, "")); got != "DIRECT" {
		t.Fatalf("got %q", got)
	}
}

func TestTrafficDeltaAndCounterReset(t *testing.T) {
	c := New(false)
	c.ObserveTraffic(mihomo.Traffic{UpTotal: 100, DownTotal: 200})
	c.ObserveTraffic(mihomo.Traffic{Up: 3, Down: 4, UpTotal: 130, DownTotal: 250})
	c.ObserveTraffic(mihomo.Traffic{UpTotal: 5, DownTotal: 10})
	c.ObserveTraffic(mihomo.Traffic{UpTotal: 8, DownTotal: 14})
	s := c.Snapshot()
	if s.Global.Bytes != (Bytes{33, 54}) {
		t.Fatalf("global = %+v", s.Global.Bytes)
	}
	if s.UploadRate != 0 || s.DownloadRate != 0 {
		t.Fatal("rates not updated")
	}
}

func TestBoundedHistory(t *testing.T) {
	t.Parallel()
	c := New(true)
	rows := make([]mihomo.Connection, 2*maxGroups)
	for i := range rows {
		key := strconv.Itoa(i)
		rows[i] = conn(key, key, 0, 0, key)
	}
	start := time.Unix(1000, 0)
	c.ObserveConnections(mihomo.ConnectionsSnapshot{Connections: rows}, start)
	s := c.Snapshot()
	if len(s.Clients) > maxGroups+1 || len(s.Proxies) > maxGroups+1 || len(s.ClientProxies) > maxGroups+1 || s.Global.Active != uint64(len(rows)) || s.Clients[overflow].Active != maxGroups {
		t.Fatal("unexpected cardinality or lost connections")
	}
	c.ObserveConnections(mihomo.ConnectionsSnapshot{}, start.Add(idleTTL))
	s = c.Snapshot()
	if len(s.Clients)+len(s.Proxies)+len(s.ClientProxies) != 0 {
		t.Fatal("expired groups retained on first empty snapshot")
	}
}

func TestOverflowPreservesTotalsAndNames(t *testing.T) {
	t.Parallel()
	c := New(true)
	rows := make([]mihomo.Connection, maxGroups+1)
	for i := range rows {
		name := strconv.Itoa(i)
		rows[i] = conn(name, name, 0, 0, name)
	}
	rows[0].Chains[0] = overflow
	rows[1].Chains[0] = `\__other__`
	observe(c, rows...)
	for i := range rows {
		rows[i].Upload = uint64(i + 1)
		rows[i].Download = 2
	}
	observe(c, rows...)
	s := c.Snapshot()
	if s.Proxies[`\__other__`].Upload != 1 || s.Proxies[`\\__other__`].Upload != 2 || s.Proxies[overflow].Upload != maxGroups+1 {
		t.Fatal("real proxy names merged with overflow")
	}
	var clients, proxies, pairs Bytes
	for _, v := range s.Clients {
		clients.add(v.Bytes)
	}
	for _, v := range s.Proxies {
		proxies.add(v.Bytes)
	}
	for _, v := range s.ClientProxies {
		pairs.add(v.Bytes)
	}
	if clients != s.Tracked || proxies != s.Tracked || pairs != s.Tracked {
		t.Fatal("lost bytes during overflow")
	}
}

func TestExpiryReusesSlotWhileOverflowActive(t *testing.T) {
	t.Parallel()
	c := New(false)
	start := time.Unix(1000, 0)
	rows := make([]mihomo.Connection, maxGroups+1)
	for i := range rows {
		key := strconv.Itoa(i)
		rows[i] = conn(key, key, 0, 0, key)
	}
	c.ObserveConnections(mihomo.ConnectionsSnapshot{Connections: rows}, start)
	c.ObserveConnections(mihomo.ConnectionsSnapshot{Connections: rows[1:]}, start.Add(idleTTL-time.Second))
	if _, ok := c.Snapshot().Clients["0"]; !ok {
		t.Fatal("expired before TTL")
	}
	rows[0] = conn("new", "new", 0, 0, "new")
	c.ObserveConnections(mihomo.ConnectionsSnapshot{Connections: rows}, start.Add(idleTTL))
	s := c.Snapshot()
	if _, ok := s.Clients["0"]; ok || s.Clients["new"].Active != 1 || s.Clients[overflow].Active != 1 {
		t.Fatal("expired slot not reused at TTL boundary")
	}
	rows[1].Upload = 5
	c.ObserveConnections(mihomo.ConnectionsSnapshot{Connections: rows}, start.Add(3*idleTTL))
	if c.Snapshot().Clients["1"].Upload != 5 {
		t.Fatal("lost active client after snapshot gap")
	}
}

func TestClientsDisabled(t *testing.T) {
	t.Parallel()
	c := NewWithClients(false, false)
	observe(c, conn("1", "c", 0, 0, "p"))
	observe(c, conn("1", "c", 10, 20, "p"))
	s := c.Snapshot()
	if len(s.Clients)+len(s.ClientProxies) != 0 || s.Proxies["p"].Download != 20 {
		t.Fatal("unexpected client or proxy data")
	}
}

func TestTrackingAndMissedTraffic(t *testing.T) {
	c := New(false)
	c.ObserveTraffic(mihomo.Traffic{UpTotal: 100, DownTotal: 100})
	observe(c, conn("1", "c", 0, 0, "p"))
	observe(c, conn("1", "c", 20, 30, "p"))
	c.ObserveTraffic(mihomo.Traffic{UpTotal: 140, DownTotal: 160})
	s := c.Snapshot()
	if s.TrackingRatio != 0.5 || s.Missed != (Bytes{20, 30}) {
		t.Fatalf("ratio/missed = %v %+v", s.TrackingRatio, s.Missed)
	}
}
