# Changelog

## [Unreleased]

## [0.2.0]

- Add optional log-stream metrics and configurable server matching.
- Add a Grafana V2 dashboard with a selectable Prometheus data source and no instance-specific metadata.
- Document dashboard import, data source selection and instance filtering.
- Bound inactive connection aggregates and support disabling client metrics.
- Retry independent subscriptions with exponential backoff.
- Remove Telegraf push mode, its flags and its two exporter metrics. Use a Prometheus scraper instead.

## [0.1.1] - 2026-09-21

### Added

- Added examples for installing, configuring and managing the exporter as a Linux systemd service.

### Changed

- Updated GitHub Actions to versions that use Node.js 24.
- Reorganized the README to introduce basic usage first and added a one-line quick start.

### Fixed

- Switched both `/traffic` and `/connections` to WebSockets. A plain HTTP GET returned only one connection snapshot, causing repeated reconnects and preventing `CONNECTION_INTERVAL` from taking effect.

## [0.1.0] - 2026-09-21

### Added

- Added continuous collection from Mihomo's `/traffic` and `/connections` HTTP streams.
- Added global, per-client, per-proxy and optional client/proxy pair aggregates.
- Added Prometheus metrics, health checks and line protocol pushes to Telegraf.
- Added per-connection deltas, counter reset handling, traffic discrepancy metrics and retries for pending data.
- Added environment configuration, automatic reconnection, graceful shutdown and periodic status logs.
- Added CLI flags for all runtime settings, plus `--help` and `--version`. Environment variables take precedence over flags.
- Added Docker, Docker Compose, GitHub Actions CI and cross-platform release builds.
- Released under the MIT License.

### Changed

- Grouped settings by component, separated defaults, parsing, validation and application lifecycle, and injected a logger per application instance.
- Focused the README on installation, configuration and troubleshooting. Moved development and architecture guides to `docs/`.

### Fixed

- Return a nonzero exit code if the listener cannot bind and wait for background workers during shutdown.
- Reject connection snapshot intervals below one millisecond or containing fractional milliseconds to prevent truncation in requests.

[Unreleased]: https://github.com/m4ex/mihomo-exporter/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/m4ex/mihomo-exporter/releases/tag/v0.2.0
