# systemd

Install the binary at `/usr/local/bin/mihomo-exporter`. Put controller settings, including `MIHOMO_SECRET` if needed, in `/etc/mihomo-exporter.env` (root-owned, mode 0600). Save this unit as `/etc/systemd/system/mihomo-exporter.service`:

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
curl -fsS http://127.0.0.1:9091/metrics
```
