package collector

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"sync/atomic"
	"time"

	"github.com/m4ex/mihomo-exporter/internal/mihomo"
)

const (
	maxProxyObjects = 2048
	maxMemberships  = 8192
)

// Names are user supplied. Exclude obvious URLs and UUIDs even in display names.
var sensitiveName = regexp.MustCompile(`(?i)://|[a-f0-9]{8}-?[a-f0-9]{4}-?[a-f0-9]{4}-?[a-f0-9]{4}-?[a-f0-9]{12}`)

func publicName(name string) bool {
	return name != "" && len(name) <= 512 && !sensitiveName.MatchString(name)
}

type ProxyCheck struct {
	Proxy, Group            string
	Alive                   bool
	DelaySeconds, Timestamp float64
}

type ProxyGroup struct {
	Name, Type, Selected string
	Members              []string
}

// ProxySnapshot is immutable after publication. No raw history or test URL survives.
type ProxySnapshot struct {
	Up          bool
	Errors      uint64
	LastSuccess int64
	Checks      []ProxyCheck
	Groups      []ProxyGroup
}

func (s *ProxySnapshot) addCheck(group, proxy string, state mihomo.ProxyState) {
	if state.Alive == nil || len(state.History) == 0 {
		return
	}
	last := state.History[len(state.History)-1]
	check := ProxyCheck{Proxy: proxy, Group: group, Alive: *state.Alive}
	if !last.Time.IsZero() {
		check.Timestamp = float64(last.Time.Unix()) + float64(last.Time.Nanosecond())/1e9
	}
	if check.Alive {
		check.DelaySeconds = float64(last.Delay) / 1000
	}
	s.Checks = append(s.Checks, check)
}

func (s *ProxySnapshot) populate(objects map[string]mihomo.Proxy) error {
	if len(objects) > maxProxyObjects {
		return errors.New("proxy object limit exceeded")
	}
	remaining := maxMemberships
	for name, p := range objects {
		if name == "" || (p.Name != "" && p.Name != name) || p.Type == "" {
			return errors.New("invalid proxy identity")
		}
		if !publicName(name) {
			continue
		}
		label := groupLabel(name)
		switch p.Type {
		case "Selector", "Fallback", "URLTest", "LoadBalance":
		default:
			if p.All == nil {
				s.addCheck("", label, p.ProxyState)
			}
			continue
		}
		remaining -= len(p.All)
		if remaining < 0 {
			return errors.New("proxy membership limit exceeded")
		}
		g := ProxyGroup{Name: label, Type: p.Type}
		if p.Type != "LoadBalance" && publicName(p.Now) && slices.Contains(p.All, p.Now) {
			g.Selected = groupLabel(p.Now)
		}
		seen := make(map[string]bool, len(p.All))
		for _, member := range p.All {
			if seen[member] || !publicName(member) {
				continue
			}
			seen[member] = true
			proxy := groupLabel(member)
			if g.Selected != "" {
				g.Members = append(g.Members, proxy)
			}
			// A provider may expose just the member name in /proxies.
			// Never substitute a check for another URL or descend into groups.
			if p.TestURL != "" {
				if state, ok := objects[member].Extra[p.TestURL]; ok {
					s.addCheck(label, proxy, state)
				}
			}
		}
		s.Groups = append(s.Groups, g)
	}
	return nil
}

// ProxyMonitor has one polling worker and any number of concurrent readers.
type ProxyMonitor struct {
	current atomic.Pointer[ProxySnapshot]
}

func (m *ProxyMonitor) Snapshot() *ProxySnapshot {
	if s := m.current.Load(); s != nil {
		return s
	}
	return &ProxySnapshot{}
}

func (m *ProxyMonitor) Poll(ctx context.Context, client *mihomo.Client) error {
	objects, err := client.Proxies(ctx)
	prev := m.Snapshot()
	next := &ProxySnapshot{Errors: prev.Errors}
	if err == nil {
		err = next.populate(objects)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		m.current.Store(&ProxySnapshot{Errors: prev.Errors + 1, LastSuccess: prev.LastSuccess})
		return err
	}
	next.Up = true
	next.LastSuccess = time.Now().Unix()
	m.current.Store(next)
	return nil
}

func (m *ProxyMonitor) Run(ctx context.Context, client *mihomo.Client, logger *slog.Logger, interval time.Duration) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := m.Poll(ctx, client); err != nil && ctx.Err() == nil {
				logger.Warn("proxy collection failed", "error", err)
			}
			timer.Reset(interval)
		}
	}
}
