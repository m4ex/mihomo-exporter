# Grafana and PromQL

Use a Prometheus data source pointed at Prometheus or VictoriaMetrics. Set the data source scrape interval to match the scraper. Each expression below is a separate query. See the [metric reference](metrics.md) for collection limits and label semantics.

Create single-value **Label values** variables in this order:

| Variable | Metric selector | Label |
| --- | --- | --- |
| `instance` | `mihomo_exporter_build_info` | `instance` |
| `group` | `mihomo_proxy_group_info{instance="$instance"}` | `group` |
| `backup` | `mihomo_proxy_group_selected{instance="$instance",group="$group"}` | `proxy` |

Scope queries to a job as well if instance labels overlap. The last two variables require `MIHOMO_COLLECT_PROXIES=true`. Pick the backup explicitly: Mihomo does not label roles.

## Selection and health

```promql
# Current selection: instant query, legend {{proxy}}
mihomo_proxy_group_selected{instance="$instance",group="$group"} == 1

# State timeline: range query, one row per {{proxy}}
mihomo_proxy_group_selected{instance="$instance",group="$group"}

# General availability and latency (seconds), legend {{proxy}}
mihomo_proxy_alive{instance="$instance"}
mihomo_proxy_delay_seconds{instance="$instance"}

# Group-specific results and age of the general check in seconds
mihomo_proxy_group_member_alive{instance="$instance",group="$group"}
mihomo_proxy_group_member_delay_seconds{instance="$instance",group="$group"}
time() - mihomo_proxy_last_check_timestamp_seconds{instance="$instance"}
```

In State timeline, map 1 to Selected and 0 to Standby, merge equal values and leave gaps disconnected. Keep the query step close to the scrape interval. LoadBalance has no selection series.

## Failover

```promql
# Observed 0 -> 1 transitions over the dashboard range (instant query)
floor((
  changes(mihomo_proxy_group_selected{instance="$instance",group="$group",proxy="$backup"}[$__range])
  + last_over_time(mihomo_proxy_group_selected{instance="$instance",group="$group",proxy="$backup"}[$__range])
) / 2)

# Approximate seconds selected with regular 30-second scrapes
30 * sum_over_time(mihomo_proxy_group_selected{instance="$instance",group="$group",proxy="$backup"}[$__range])
```

The transition formula counts rising edges, excluding an initial 1. Manual changes count too. Replace 30 with the actual scrape interval in seconds. Selection duration includes idle time. Polls, scrapes and dashboard steps can miss brief changes. Gaps can hide transitions and bias duration; check `mihomo_proxy_collector_up` alongside these panels.

## Traffic and connections

```promql
# Tracked download bytes/s by profile
rate(mihomo_proxy_download_bytes_total{instance="$instance"}[$__rate_interval])

# Active connections by profile
mihomo_proxy_active_connections{instance="$instance"}

# Tracked download bytes/s for the currently selected direct profile
rate(mihomo_proxy_download_bytes_total{instance="$instance"}[$__rate_interval])
and on(instance,proxy)
(mihomo_proxy_group_selected{instance="$instance",group="$group"} == 1)
```

Plot these alongside the timeline. Traffic uses `chains[0]`; earlier connections can remain active after a switch, and other groups can use the same profile. A nested group name may have no matching traffic series. The join cannot attribute bytes exclusively to a group.

## Dial errors

```promql
# VPS failures per minute (configure MIHOMO_VPS_HOSTS first)
60 * sum by (reason) (rate(mihomo_dial_errors_total{instance="$instance",target="vps"}[5m]))

# Estimated count over the selected Grafana range
sum by (reason, route, target) (increase(mihomo_dial_errors_total{instance="$instance"}[$__range]))
```
