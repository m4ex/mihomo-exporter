# Mihomo Exporter

Prometheus exporter for Mihomo traffic, active connections and dial failures. It counts warnings and errors without storing log messages.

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

Environment variables override flags. See `./mihomo-exporter --help` for all options.

| Variable | Default | Meaning |
| --- | --- | --- |
| `MIHOMO_URL` | `http://127.0.0.1:9090` | Controller base URL |
| `PROMETHEUS_LISTEN` | `:9091` | HTTP listen address; restrict access because client metrics include IPs |
| `ENABLE_CLIENTS` | `true` | Per-client metrics |
| `ENABLE_CLIENT_PROXY` | `false` | Client/proxy pairs, requires client metrics |
| `MIHOMO_COLLECT_LOGS` | `true` | Count warning and error events |
| `MIHOMO_VPS_HOSTS` | empty | Space-separated proxy server names and IPs for `target="vps"`, without ports |

## Prometheus or vmagent

For a scraper on the same host:

```yaml
scrape_configs:
  - job_name: mihomo
    scrape_interval: 30s
    static_configs:
      - targets: ['127.0.0.1:9091']
```

[Metrics and PromQL](docs/README.md) · [Grafana dashboard](docs/grafana/README.md) · [systemd](docs/deployment/systemd.md) · [Development](docs/development.md) · [MIT license](LICENSE)
