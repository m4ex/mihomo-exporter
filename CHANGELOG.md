# Changelog

This project was forked from [tiancheng91/mihomo-exporter](https://github.com/tiancheng91/mihomo-exporter)
after v0.1.1 at commit [4095b7b](https://github.com/tiancheng91/mihomo-exporter/commit/4095b7b02a6004b2de1ccad87b3648dccce1bb82).
The first release of this fork was v0.2.0.

## [0.3.0]

### Added

- Enable `MIHOMO_COLLECT_PROXIES=true` to discover Selector, Fallback, URLTest and LoadBalance groups and track selections where applicable.
- Export existing Mihomo health checks, including availability and latency for each group's test URL.
- Monitor polling errors, collector availability and the time of the last successful poll. The default polling interval is 15 seconds.

### Changed

- Consolidated the metric reference and Grafana examples, including PromQL for selection history, failover and traffic.

### Removed

- Removed the Dockerfile, Compose configuration and `make docker-build` target.
- Removed the legacy Grafana dashboard and preview.

## [0.2.0]

- Switched to Prometheus-only output and removed Telegraf push support.
- Added optional log monitoring, dial error metrics and configurable server matching.
- Added a Grafana dashboard with data source and instance selection.
- Bounded connection aggregates and added a switch for per-client metrics.
- Added independent reconnects with exponential backoff.

[0.2.0]: https://github.com/m4ex/mihomo-exporter/releases/tag/v0.2.0
