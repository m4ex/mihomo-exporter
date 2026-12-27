package collector

import (
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/m4ex/mihomo-exporter/internal/mihomo"
)

const (
	maxGroups = 1024
	idleTTL   = time.Hour
	overflow  = "__other__"
)

type Bytes struct{ Upload, Download uint64 }

func (b *Bytes) add(d Bytes) {
	b.Upload += d.Upload
	b.Download += d.Download
}

func (b Bytes) delta(prev Bytes) Bytes {
	return Bytes{b.Upload - min(b.Upload, prev.Upload), b.Download - min(b.Download, prev.Download)}
}

type Aggregate struct {
	Bytes
	Active uint64
}

type group struct {
	Aggregate
	lastSeen time.Time
}

type Pair struct{ Client, Proxy string }

type Snapshot struct {
	Global                   Aggregate
	UploadRate, DownloadRate uint64
	Clients, Proxies         map[string]Aggregate
	ClientProxies            map[Pair]Aggregate
	Tracked, Missed          Bytes
	TrackingRatio            float64
	StreamConnected          map[string]bool
}

type Collector struct {
	mu          sync.RWMutex
	data        Snapshot
	clients     map[string]group
	proxies     map[string]group
	pairs       map[Pair]group
	connections map[string]Bytes
	baseline    Bytes
	hasBaseline bool
	interval    Bytes
}

func New(pairs bool) *Collector { return NewWithClients(true, pairs) }

func NewWithClients(clients, pairs bool) *Collector {
	c := &Collector{}
	c.data.TrackingRatio = 1
	c.data.StreamConnected = map[string]bool{"traffic": false, "connections": false}
	c.proxies = make(map[string]group)
	if clients {
		c.clients = make(map[string]group)
	}
	if clients && pairs {
		c.pairs = make(map[Pair]group)
	}
	return c
}

func ResolveProxyNode(conn mihomo.Connection) string {
	if len(conn.Chains) == 0 || conn.Chains[0] == "" {
		return "DIRECT"
	}
	return conn.Chains[0]
}

func (c *Collector) ObserveTraffic(v mihomo.Traffic) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := &c.data
	s.UploadRate, s.DownloadRate = v.Up, v.Down
	current := Bytes{v.UpTotal, v.DownTotal}
	delta := current.delta(c.baseline)
	c.baseline = current
	tracked := c.interval
	c.interval = Bytes{}
	if !c.hasBaseline {
		c.hasBaseline = true
		return
	}
	s.Global.Bytes.add(delta)
	s.Missed.add(delta.delta(tracked))
	total := float64(delta.Upload) + float64(delta.Download)
	observed := float64(tracked.Upload) + float64(tracked.Download)
	switch {
	case total > 0:
		s.TrackingRatio = observed / total
	case observed > 0:
		s.TrackingRatio = 0
	default:
		s.TrackingRatio = 1
	}
}

func resetActive[K comparable](groups map[K]group, now time.Time) bool {
	needsExpiry := false
	for key, value := range groups {
		if now.Sub(value.lastSeen) >= idleTTL {
			if value.Active == 0 {
				delete(groups, key)
				continue
			}
			// After a long gap, check previously active groups against this snapshot.
			needsExpiry = true
		}
		if value.Active != 0 {
			value.Active = 0
			groups[key] = value
		}
	}
	return needsExpiry
}

func expireInactive[K comparable](groups map[K]group, now time.Time) {
	maps.DeleteFunc(groups, func(_ K, v group) bool {
		return v.Active == 0 && now.Sub(v.lastSeen) >= idleTTL
	})
}

// Escape the reserved label and its escaped forms without merging real names.
func groupLabel(name string) string {
	if name == overflow || strings.HasPrefix(name, `\`) {
		return `\` + name
	}
	return name
}

func record[K comparable](groups map[K]group, key, other K, delta Bytes, now time.Time) {
	if groups == nil {
		return
	}
	v, exists := groups[key]
	_, hasOverflow := groups[other]
	if !exists && (len(groups) > maxGroups || len(groups) == maxGroups && !hasOverflow) {
		key = other
		v = groups[key]
	}
	v.Active++
	v.Bytes.add(delta)
	v.lastSeen = now
	groups[key] = v
}

func (c *Collector) ObserveConnections(snapshot mihomo.ConnectionsSnapshot, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := &c.data
	expireClients := resetActive(c.clients, now)
	expireProxies := resetActive(c.proxies, now)
	expirePairs := resetActive(c.pairs, now)
	next := make(map[string]Bytes, len(snapshot.Connections))
	for _, conn := range snapshot.Connections {
		if _, duplicate := next[conn.ID]; duplicate || conn.ID == "" {
			continue
		}
		current := Bytes{conn.Upload, conn.Download}
		next[conn.ID] = current
		var delta Bytes
		if prev, ok := c.connections[conn.ID]; ok {
			delta = current.delta(prev)
			c.interval.add(delta)
			s.Tracked.add(delta)
		}
		client, proxy := groupLabel(conn.Metadata.SourceIP), groupLabel(ResolveProxyNode(conn))
		record(c.clients, client, overflow, delta, now)
		record(c.proxies, proxy, overflow, delta, now)
		record(c.pairs, Pair{client, proxy}, Pair{overflow, overflow}, delta, now)
	}
	if expireClients {
		expireInactive(c.clients, now)
	}
	if expireProxies {
		expireInactive(c.proxies, now)
	}
	if expirePairs {
		expireInactive(c.pairs, now)
	}
	c.connections = next
	s.Global.Active = uint64(len(next))
}

func (c *Collector) SetStreamConnected(stream string, connected bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data.StreamConnected[stream] = connected
}

func totals[K comparable](groups map[K]group) map[K]Aggregate {
	if len(groups) == 0 {
		return nil
	}
	out := make(map[K]Aggregate, len(groups))
	for k, v := range groups {
		out[k] = v.Aggregate
	}
	return out
}

func (c *Collector) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s := c.data
	s.Clients = totals(c.clients)
	s.Proxies = totals(c.proxies)
	s.ClientProxies = totals(c.pairs)
	s.StreamConnected = maps.Clone(s.StreamConnected)
	return s
}
