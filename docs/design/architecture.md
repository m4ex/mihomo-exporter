# Stream accounting

`internal/app` starts independent workers for `/traffic`, `/connections` and optionally `/logs?level=warning`. They share controller credentials and retry policy. Cancellation stops reads and retry timers. HTTP scrapes use in-memory state, never controller requests.

`internal/collector` establishes a baseline on the first observation. Only positive byte deltas accumulate. The connection map tracks unique IDs in the latest snapshot. Client, proxy and pair aggregates each retain up to 1024 keys plus `__other__`. Inactive entries expire after one hour during snapshot processing. Returning keys can restart at zero; limits apply to current memory, not historical series in the database.

The overflow label `__other__` is reserved. Real names equal to it or starting with a backslash get one extra leading backslash.

Traffic and connection samples arrive independently. A connection seen in only one snapshot contributes no tracked bytes. Short-lived connections and timing differences affect missed-byte estimates and may cause the tracking ratio to exceed one.

`internal/mihomo` processes log messages up to 64 KiB without persisting payloads. Invalid frames can interrupt the subscription. Counters survive reconnects. No request or client addresses are used as log labels.
