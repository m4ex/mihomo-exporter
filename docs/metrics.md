# Metric reference

Scrapes read in-memory state. Counters end in `_total` and reset on exporter restart. Other metrics are gauges. Timestamps are Unix seconds. See [Grafana queries](grafana.md) and [configuration](../README.md#configuration).

## Exporter and streams

| Metric | Meaning |
| --- | --- |
| `mihomo_exporter_build_info{version,commit}` | 1 for the running build |
| `mihomo_exporter_stream_connected{stream}` | 1 after the first sample on the current `traffic` or `connections` stream, 0 when disconnected |

Traffic, connection and optional log subscriptions reconnect independently. Check scraper `up` and the corresponding stream gauges when interpreting gaps.

## Traffic and connections

| Metric | Meaning |
| --- | --- |
| `mihomo_upload_bytes_total`, `mihomo_download_bytes_total` | Accumulated positive changes in controller totals |
| `mihomo_upload_bytes_per_second`, `mihomo_download_bytes_per_second` | Current rates from the traffic stream |
| `mihomo_active_connections` | Active connections in the latest snapshot |
| `mihomo_exporter_tracked_upload_bytes_total`, `mihomo_exporter_tracked_download_bytes_total` | Bytes tracked across connection snapshots |
| `mihomo_exporter_missed_upload_bytes_total`, `mihomo_exporter_missed_download_bytes_total` | Estimated traffic missed by connection tracking |
| `mihomo_exporter_connection_tracking_ratio` | Tracked bytes divided by traffic bytes for the latest traffic interval |

For each prefix below, append `upload_bytes_total`, `download_bytes_total` or `active_connections`. For example, `mihomo_proxy_download_bytes_total{proxy}` counts tracked downloads.

| Prefix | Labels | Source |
| --- | --- | --- |
| `mihomo_proxy_` | `proxy` | First entry of the connection's `chains` |
| `mihomo_client_` | `client` | Source IP, enabled by `ENABLE_CLIENTS` |
| `mihomo_client_proxy_` | `client,proxy` | Pair, enabled by `ENABLE_CLIENT_PROXY` |

The first observation establishes a baseline. A connection seen only once contributes no tracked bytes. Independent stream timing can push the tracking ratio above one.

Each dimension retains up to 1,024 keys plus `__other__` for overflow. Inactive keys expire after an hour during snapshot processing. Returning counters can restart at zero. Names equal to `__other__` or starting with a backslash get one extra leading backslash.

## Logs and dial errors

| Metric | Meaning |
| --- | --- |
| `mihomo_log_stream_up` | 1 after the handshake, 0 when disconnected |
| `mihomo_log_stream_reconnects_total` | Successful subscriptions after the first |
| `mihomo_log_stream_last_message_timestamp_seconds` | Receipt time, initially zero; silence is normal |
| `mihomo_log_messages_total{level}` | Received warnings and errors |
| `mihomo_dial_errors_total{reason,route,target}` | Recognized TCP/UDP dial failures, once per message |

`MIHOMO_COLLECT_LOGS` adds at most 77 series. Message counters appear after the first subscription. Dropped events cannot be replayed. Messages are limited to 64 KiB and their contents are discarded after classification.

`route` is `DIRECT`, `PROXY` or `unknown`. An explicit direct dial is `target="other"`. For other routes only an adapter's `host:port connect error:` identifies a proxy. Configured matches are `vps`, nonmatches are `other`. Bare dials, missing configuration or conflicting endpoints yield `unknown`. If the nested dial uses a different address, both hosts must be configured and the ports must match. Include the server name and its IPs in `MIHOMO_VPS_HOSTS`.

Nested error text is matched in order: `context_canceled`, `dns_error`, `tls_error`, `connection_refused`, `connection_reset`, `network_unreachable`, `timeout`, `other`. Cancellation alone does not establish a network outage.

## Proxy groups and health checks

Set `MIHOMO_COLLECT_PROXIES=true` or pass `--mihomo-collect-proxies`. The default is off: no requests and no metrics from this collector. `MIHOMO_PROXY_POLL_INTERVAL` (`--mihomo-proxy-poll-interval`, default `15s`) must be positive. Environment variables override flags.

The worker uses `MIHOMO_URL`, `MIHOMO_SECRET` and `HTTP_TIMEOUT` (default `5s`). It issues one read-only `GET /proxies` at startup and waits one interval after each attempt. Scrapes read memory. Polling does not trigger `/delay`, change a selection or schedule a Mihomo test. A successful poll can return an old check, especially with lazy checks.

| Metric | Meaning |
| --- | --- |
| `mihomo_proxy_group_info{group,type}` | 1 for a discovered Selector, Fallback, URLTest or LoadBalance group |
| `mihomo_proxy_group_selected{group,proxy}` | 1 for the direct member named by `now`, 0 for other direct members |
| `mihomo_proxy_alive{proxy}` | General `alive` after a check: 1 for available, 0 for unavailable |
| `mihomo_proxy_delay_seconds{proxy}` | Positive delay of the latest successful attempt, omitted if the latest attempt failed |
| `mihomo_proxy_last_check_timestamp_seconds{proxy}` | Time of the latest general attempt, including failures, when available |
| `mihomo_proxy_group_member_alive{group,proxy}` | Member availability for the group's exact test URL |
| `mihomo_proxy_group_member_delay_seconds{group,proxy}` | Positive delay for that URL if its latest attempt succeeded |
| `mihomo_proxy_collector_up` | 1 if the latest poll succeeded, otherwise 0 |
| `mihomo_proxy_collector_errors_total` | Failed polls since exporter start |
| `mihomo_proxy_collector_last_success_timestamp_seconds` | Last successful poll, initially 0 |

### Reading the results

- **Selection:** Selector, Fallback and URLTest expose `now` for new connections. Missing, empty or out-of-list `now` suppresses the group's selection series. LoadBalance distributes connections and has no single selection. With nested groups, follow the selected group separately. No recursive paths are exported. Fallback can return its first member when every check failed.
- **General checks:** Only non-group adapters produce general metrics. Mihomo initializes `alive` to true. Without history or an explicit `alive`, check metrics are absent. The last history entry supplies the time and delay. A failed check yields `alive=0` and no delay. Zero delays are omitted; 245 ms becomes 0.245 seconds.
- **Group checks:** The collector matches `member.extra[group.testUrl]` exactly, including for a nested member's own check. A missing URL, missing entry or empty history yields no group check metrics. Selector can omit its default URL. Mihomo's `AliveForTestUrl` can fall back to general availability, but that result could belong to another URL. An unexpected HTTP status can fail the URL-specific check while general availability remains true. Groups sharing a URL share its result; the API does not identify which group ran it.
- **Subscriptions:** `/proxies` can list a provider member in `all` without returning its object. Selection remains visible where applicable. Health data requires the member object. No additional provider requests are made. Identical names cannot distinguish multiple providers. See Mihomo v1.19.35 [API](https://github.com/MetaCubeX/mihomo/blob/v1.19.35/hub/route/proxies.go), [checks](https://github.com/MetaCubeX/mihomo/blob/v1.19.35/adapter/adapter.go) and [groups](https://github.com/MetaCubeX/mihomo/tree/v1.19.35/adapter/outboundgroup).
- **Failures:** Check scraper `up` for exporter reachability and `mihomo_proxy_collector_up` for a usable controller response. On timeout, HTTP error, invalid response or size limit, only the three collector diagnostics remain from this collector. The next successful poll replaces the entire snapshot, dropping removed or renamed objects. Historical data and scraper staleness depend on storage settings.

### Limits and privacy

The collector accepts responses up to 8 MiB, 2,048 top-level objects and 8,192 group member entries per snapshot. Duplicate names within a group produce one set of samples. Each profile adds at most three series, each group one, and each direct membership at most three. No URL, server, protocol, provider or path dimensions are added. Limits bound current series; name changes can still grow historical cardinality.

Group and profile names are visible to scrapers and dashboard users. This collector skips names longer than 512 bytes or containing `://` or UUID-like strings. This cannot detect arbitrary secrets in names. Use non-sensitive names, restrict access and protect storage. Existing traffic labels are unchanged. The same [escaping rules](#traffic-and-connections) apply.
