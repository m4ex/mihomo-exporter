# Metrics and queries

`mihomo_upload_bytes_total`, `mihomo_download_bytes_total` and `mihomo_active_connections` describe observed traffic and active connections. The `mihomo_client_`, `mihomo_proxy_` and optional `mihomo_client_proxy_` families break down sampled connections. Short connections may be missed. See [accounting](design/architecture.md) and the [Grafana template](grafana/mihomo-exporter.json).

| Log metric | Meaning |
| --- | --- |
| `mihomo_log_stream_up` | 1 after the handshake, 0 when disconnected |
| `mihomo_log_stream_reconnects_total` | Successful subscriptions after the first |
| `mihomo_log_stream_last_message_timestamp_seconds` | Receipt time, initially zero; silence is normal |
| `mihomo_log_messages_total{level}` | Received warnings and errors |
| `mihomo_dial_errors_total{reason,route,target}` | Recognized TCP/UDP dial failures, once per message |

Log collection adds at most 77 series. Message counters appear after the first subscription. Check `up` and stream gauges for gaps: dropped events cannot be replayed. Restarts reset counters.

`route` is `DIRECT`, `PROXY` or `unknown`. An explicit direct dial is `target="other"` even if the request goes to a VPS address. For other routes only an adapter's `host:port connect error:` identifies a proxy. Configured matches are `vps`, nonmatches are `other`. Bare dials, missing configuration or conflicting endpoints yield `unknown`. If the nested dial uses a different address, both hosts must be configured and the ports must match. Include the server name and its IPs in `MIHOMO_VPS_HOSTS`.

Nested error text is matched in order: `context_canceled`, `dns_error`, `tls_error`, `connection_refused`, `connection_reset`, `network_unreachable`, `timeout`, `other`. Cancellation alone does not establish a network outage. Active connections do not measure attempts.

```promql
# VPS failures per minute
60 * sum by (reason) (rate(mihomo_dial_errors_total{target="vps"}[5m]))

# Estimated count over the selected Grafana range
sum by (reason, route, target) (increase(mihomo_dial_errors_total[$__range]))
```
