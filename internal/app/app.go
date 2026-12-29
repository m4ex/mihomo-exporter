// Package app coordinates the HTTP server and independent Mihomo subscriptions.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/m4ex/mihomo-exporter/internal/collector"
	"github.com/m4ex/mihomo-exporter/internal/config"
	"github.com/m4ex/mihomo-exporter/internal/mihomo"
	promoutput "github.com/m4ex/mihomo-exporter/internal/prometheus"
	"github.com/prometheus/client_golang/prometheus"
)

func Run(parent context.Context, cfg config.Config, logger *slog.Logger, version, commit string) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if parent.Err() != nil {
		return nil
	}
	listener, err := net.Listen("tcp", cfg.Prometheus.Listen)
	if err != nil {
		return fmt.Errorf("listen for Prometheus: %w", err)
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	client := mihomo.NewClient(cfg.Mihomo.URL, cfg.Mihomo.Secret, cfg.HTTP.Timeout)
	defer client.Close()
	agg := collector.NewWithClients(cfg.EnableClients, cfg.EnableClientProxy)
	collectors := []prometheus.Collector{promoutput.NewExporter(agg, cfg.EnableClientProxy, version, commit)}
	var workers sync.WaitGroup
	start := func(work func()) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			work()
		}()
	}
	if cfg.CollectLogs {
		logs := mihomo.NewLogStream(cfg.VPSHosts)
		collectors = append(collectors, logs.Registry)
		start(func() { logs.Run(ctx, client, logger, cfg.Mihomo.ReconnectInterval) })
	}
	if cfg.CollectProxies {
		monitor := &collector.ProxyMonitor{}
		collectors = append(collectors, promoutput.NewProxyExporter(monitor))
		start(func() { monitor.Run(ctx, client, logger, cfg.ProxyPollInterval) })
	}
	subscribe := func(name string, stream func(func()) error) {
		start(func() {
			mihomo.Reconnect(ctx, logger, name, cfg.Mihomo.ReconnectInterval, func(ready func()) error {
				defer agg.SetStreamConnected(name, false)
				return stream(sync.OnceFunc(func() {
					ready()
					agg.SetStreamConnected(name, true)
				}))
			})
		})
	}
	subscribe("traffic", func(ready func()) error {
		return client.StreamTraffic(ctx, func(v mihomo.Traffic) {
			ready()
			agg.ObserveTraffic(v)
		})
	})
	subscribe("connections", func(ready func()) error {
		return client.StreamConnections(ctx, cfg.Mihomo.ConnectionInterval, func(v mihomo.ConnectionsSnapshot) {
			ready()
			agg.ObserveConnections(v, time.Now())
		})
	})
	server := promoutput.NewServer(cfg.Prometheus.Listen, collectors...)
	serverErrors := make(chan error, 1)
	start(func() { serverErrors <- server.Serve(listener) })
	logger.Info("serving metrics", "address", listener.Addr(), "version", version)
	select {
	case <-ctx.Done():
	case err = <-serverErrors:
	}
	cancel()
	shutdownCtx, stop := context.WithTimeout(context.Background(), cfg.HTTP.Timeout)
	defer stop()
	if shutdownErr := server.Shutdown(shutdownCtx); shutdownErr != nil {
		err = errors.Join(err, shutdownErr, server.Close())
	}
	workers.Wait()
	return err
}
