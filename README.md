# `sweeney/common`

Shared Go packages used across Sweeney services. This is a **multi-module repo**:
each top-level directory is its own Go module with its own `go.mod`, so a consumer
only pulls the dependencies of the module it actually imports.

> Why multi-module and not one module with subpackages: a single `go.mod` would
> carry the *union* of every dependency (AWS SDK, SQLite, JWT, …). A constrained
> consumer — e.g. a Raspberry Pi Zero daemon importing only `iot` — must not drag
> in the AWS SDK for code it never calls. Separate modules keep each consumer's
> dependency graph minimal.

## Modules

| Module | Import path | Status | Pulls in |
|---|---|---|---|
| `iot` | `github.com/sweeney/common/iot` | **landed — `iot/v0.1.2`** | Paho MQTT, go-gpiocdev only |
| `db` | `github.com/sweeney/common/db` | **landed — `db/v0.1.0`** (from identity/common) | modernc sqlite |
| `backup` | `github.com/sweeney/common/backup` | **landed — `backup/v0.1.1`** (from identity/common) | AWS SDK (R2/S3), sqlite |
| `web` | `github.com/sweeney/common/web` | **landed — `web/v0.3.0`** (from identity/common; `apiauth`, `serve` from the services) | `x/time`, `yaml.v3` |
| `remoteconfig` | `github.com/sweeney/common/remoteconfig` | **landed — `remoteconfig/v0.2.0`** (config.swee.net client; replaces the copies in statehouse, countinghouse, greenhouse, pi-price-screen) | stdlib only |
| `devices` | `github.com/sweeney/common/devices` | **landed — `devices/v0.2.0`** (the `devices_<site>` schema, with asset fields, `cylinder`, `part_of` and `telemetry`; replaces the copies in statehouse, countinghouse, greenhouse) | stdlib only |
| `lifecycle` | `github.com/sweeney/common/lifecycle` | **landed — `lifecycle/v0.2.0`** (the daemon runtime from `iot.Run`: signals, STARTUP/ready/HEARTBEAT/SHUTDOWN, cancellable work; `v0.2.0` adds `Config.Next`; tanktemp runs on it, `iot` not yet) | stdlib only |
| `health` | `github.com/sweeney/common/health` | **landed — `health/v0.1.0`** (the always-200 `/healthz` of boiler-sensor and pi-price-screen, plus `health/sysinfo`) | stdlib only |
| `mqttpub` | `github.com/sweeney/common/mqttpub` | **landed — `mqttpub/v0.2.0`** (the MQTT publisher, retry and broker test helpers from ups-mqtt, with netmon's `Watch`; `v0.2.0` adds `Subscribe`; tanktemp runs on it; see [`mqttpub-DESIGN.md`](mqttpub-DESIGN.md)) | Paho MQTT only |
| `wire` | `github.com/sweeney/common/wire` | **landed — `wire/v0.2.0`** (typed decoders for tanktemp's, boiler-sensor's and washhouse's MQTT payloads, and washhouse's encoders; see [`wire/README.md`](wire/README.md)) | stdlib only |

`auth` stays in `github.com/sweeney/identity/common`, identity's own client library.

See [`PLAN.md`](PLAN.md) for what lands when and why.

## Versioning

Each module is tagged independently with a path-prefixed semver tag:

```
iot/v0.1.0
db/v0.1.0
```

Consumers pin an exact version (`go get github.com/sweeney/common/iot@v0.1.0`).
Never make a breaking change without bumping the module's minor (pre-1.0) or
major (post-1.0) version.

## Status

Every module in the table has landed and is tagged. Each has its own README
(and a `<module>-DESIGN.md` beside this file where there is one), except
`iot`, which is described here. `iot` came first, and is now at `iot/v0.1.2`. It is the
sensor-agnostic engine extracted from `boiler-sensor`, purely generic (no
boiler/CH/HW vocabulary). Packages:

- `iot/profile` — `Channel`/`SensorProfile`: the per-binary config (channels,
  pins, events, topics, payload root, web title) that drives everything.
- `iot/logic` — channel-keyed debounce/baseline/heartbeat `Detector`
  (`NewProfileDetector`/`ProcessValues`/`GenericEvent`); zero gpio/mqtt/os
  imports, time injected, 100% test coverage.
- `iot/gpio` — generic `ChannelReader` (real Linux `go-gpiocdev` +
  `FakeChannelReader` + non-Linux stub); per-channel active-low inversion is the
  only place inversion happens.
- `iot/mqtt` — the resilient publisher (reconnect with capped backoff, offline
  ring buffer, last-will, RECONNECTED notice) plus the ordered
  `FormatEventPayload` and system-payload formatting.
- `iot/status` — thread-safe N-channel tracker with an ordered (profile-order)
  JSON encoder (shared by the MQTT heartbeat and each service's status page).
- `iot` (root) — `Run`: the daemon runtime shared by every sensor binary. Polls
  the reader, debounces, publishes transition events and lifecycle messages
  (STARTUP / ready+scheduled HEARTBEAT / SHUTDOWN), handles signals, and keeps
  the tracker updated. Eliminates the per-binary poll-loop boilerplate.

The HTTP/HTML status **UI is intentionally not in `iot`** — it's service-specific
presentation, so each sensor binary rolls its own (see each repo's `internal/web`).
`iot` stays focused on the engine + runtime.

A wire-contract self-test (`iot/wire_contract_test.go`) proves a 2-channel
boiler-shaped profile reproduces the exact legacy boiler bytes, plus a 1-channel
doorbell-shaped smoke test; `iot/runner_test.go` covers the runtime lifecycle.
boiler-sensor is the live consumer; doorbell-sensor validated the API and is
parked. `iot` is scoped to GPIO on/off sensors. See `PLAN.md`.
