# Development

```sh
make check
go test -race -cover ./...
go test -bench ObserveLog -benchmem ./internal/mihomo
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o mihomo-exporter-arm64 ./cmd/mihomo-exporter
```

Tests use local WebSocket servers. Before tagging `vX.Y.Z`, add a matching `## [X.Y.Z]` section to `CHANGELOG.md`. The release workflow tests and packages Linux, macOS and Windows binaries with the license and checksums.
