# Grafana dashboard

The dashboard shows traffic by proxy and client, connection tracking and stream status. For dial failures, see [PromQL examples](../README.md).

## Import

1. Download [mihomo-exporter.json](mihomo-exporter.json). Grafana must support `dashboard.grafana.app/v2`.
2. In Grafana, open **Dashboards → Import** and upload the file.
3. Select the Prometheus data source and exporter instances, then save.

## Troubleshooting

- **Empty instance selector:** check that your scraper retains `mihomo_exporter_build_info` with its `instance` label.
- **Empty client panels:** enable `ENABLE_CLIENTS=true` and retain `mihomo_client_*` metrics.
- **Traffic totals differ:** `mihomo_exporter_tracked_*` can miss short connections between snapshots. Select one instance to avoid combining clients or proxies with the same label across instances.
