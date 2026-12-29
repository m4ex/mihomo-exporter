# Mihomo Exporter

Prometheus exporter for Mihomo traffic, active connections and dial failures. It counts warnings and errors without storing log messages. Optional proxy monitoring reports group selections and existing Mihomo health checks.

## Quick start

Run `make build` with Go 1.23+ or unpack a [release](https://github.com/m4ex/mihomo-exporter/releases) after verifying `checksums.txt`. If the controller requires authentication, set `MIHOMO_SECRET` before starting the exporter.

```sh
PROMETHEUS_LISTEN=127.0.0.1:9091 ./mihomo-exporter
```

Check the streams in another terminal. Each connected stream should report `1`:

```sh
curl -fsS http://127.0.0.1:9091/metrics | grep -E '^mihomo_(exporter_stream_connected|log_stream_up)'
```

## Configuration

Environment variables override flags. Use `--help` to list options and `--version` to check the build.

| Variable | Flag | Default | Meaning |
| --- | --- | --- | --- |
| `MIHOMO_URL` | `--mihomo-url` | `http://127.0.0.1:9090` | Controller base URL |
| `MIHOMO_SECRET` | `--mihomo-secret` | empty | Controller Bearer secret; prefer the environment |
| `CONNECTION_INTERVAL` | `--connection-interval` | `1s` | Connection snapshot interval, in whole milliseconds |
| `RECONNECT_INTERVAL` | `--reconnect-interval` | `1s` | Initial stream retry delay |
| `HTTP_TIMEOUT` | `--http-timeout` | `5s` | Transport timeouts, proxy request deadline and shutdown timeout |
| `OUTPUT_PROMETHEUS` | `--output-prometheus` | `true` | Required; Prometheus is the only output |
| `PROMETHEUS_LISTEN` | `--prometheus-listen` | `:9091` | HTTP listen address |
| `ENABLE_CLIENTS` | `--enable-clients` | `true` | Per-client metrics |
| `ENABLE_CLIENT_PROXY` | `--enable-client-proxy` | `false` | Client/proxy pairs; requires client metrics |
| `MIHOMO_COLLECT_LOGS` | `--mihomo-collect-logs` | `true` | Count warning and error events |
| `MIHOMO_VPS_HOSTS` | `--mihomo-vps-hosts` | empty | Space-separated server names and IPs for `target="vps"`, without ports |
| `MIHOMO_COLLECT_PROXIES` | `--mihomo-collect-proxies` | `false` | Read proxy groups and existing checks |
| `MIHOMO_PROXY_POLL_INTERVAL` | `--mihomo-proxy-poll-interval` | `15s` | Wait between proxy polls |
| `LOG_LEVEL` | `--log-level` | `info` | Exporter logging: `debug`, `info`, `warn`, `error` |

Enable proxy monitoring with `MIHOMO_COLLECT_PROXIES=true`. The exporter reads `GET /proxies` once per poll. It never requests a delay test or changes the selection.

**Security:** The default listener accepts connections on all interfaces. Restrict access to `/metrics`: labels can include client IP addresses and proxy or group names. Keep credentials out of names. Set `ENABLE_CLIENTS=false` to omit client IP labels.

## Prometheus or vmagent

For a scraper on the same host:

```yaml
scrape_configs:
  - job_name: mihomo
    scrape_interval: 30s
    static_configs:
      - targets: ['127.0.0.1:9091']
```

`/healthz` checks the HTTP server. Check the [collector metrics](docs/metrics.md) for controller connectivity. See [Grafana and PromQL](docs/grafana.md) for panel examples.

## systemd

Install the binary at `/usr/local/bin/mihomo-exporter`. Create `/etc/mihomo-exporter.env` (root-owned, mode `0600`) with one `KEY=value` per line. Include `MIHOMO_SECRET` if required. Save this unit as `/etc/systemd/system/mihomo-exporter.service`:

```ini
[Unit]
Description=Mihomo Prometheus exporter
After=network.target

[Service]
DynamicUser=yes
Environment=PROMETHEUS_LISTEN=127.0.0.1:9091
EnvironmentFile=/etc/mihomo-exporter.env
ExecStart=/usr/local/bin/mihomo-exporter
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now mihomo-exporter
```

## Development

Tests use local HTTP and WebSocket servers. To check the project and cross-compile for Linux ARM64:

```sh
make check
go test -race -cover ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o mihomo-exporter-arm64 ./cmd/mihomo-exporter
```

The release workflow reads the matching `## [X.Y.Z]` section of the [changelog](CHANGELOG.md) when a `vX.Y.Z` tag is pushed.

## Acknowledgements

This project is based on [mihomo-exporter](https://github.com/tiancheng91/mihomo-exporter) by [tiancheng91](https://github.com/tiancheng91). See the [MIT license](LICENSE).
