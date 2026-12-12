<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- SPDX-FileCopyrightText: 2026 Tommy Bazire -->

# Changelog — EEBUS Bridge add-on

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Versions follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

_Nothing yet._

## [0.7.0] - 2026-12-12

Migration of the dev channel (`0.13.2-dev` … `0.14.0-dev`, validated on a
real device — Saunier Duval SR940) to the production add-on.

### Added

- **`sensors.force_update` option** (off by default,
  [#73](https://github.com/tbazire/homeassistant-addons/issues/73)): when
  enabled, every sensor discovery payload carries HA's `force_update` flag,
  so HA records a state update on **every** MQTT publish even when the value
  is unchanged — sensors then refresh at poll cadence instead of at the
  device's own value-change cadence (commonly 60 s on HVAC gateways,
  regardless of `poll_interval`). The README's new *Sensor update cadence*
  section documents the underlying behaviour (HA skips identical states;
  the add-on has no publish throttle — every poll reply and device push goes
  to MQTT immediately).

### Fixed

- **The add-on is now a native s6-rc service** (layout of the official
  Grafana add-on) instead of the legacy `/etc/services.d` compat layout.
  Device validation of the dev channel proved the legacy layer never
  delivered SIGTERM to the bridge at stop: no shutdown log trail, s6 wait
  timeout, daemon processes outliving the shutdown, add-on flagged errored —
  and the wedged gateway SHIP session re-armed the #57 double-connection
  (4201) loop on the next start. As a native longrun, the service gets
  s6-rc supervision with a per-service `timeout-stop` (15 s — covering the
  daemon teardown and the bridge's 10 s `cmd.WaitDelay` fallback, under the
  add-on `timeout: 30`).
- **The daemon now shuts down gracefully when the add-on is stopped or
  rebooted.** The bridge supervised `eebusd` with `exec.CommandContext`,
  whose default cancellation is SIGKILL: on every add-on stop the daemon was
  killed without running its clean teardown, so the SHIP session was closed
  abruptly and the gateway kept it as a stale session. The bridge now
  delivers SIGTERM so the daemon tears down (clean SHIP close, mDNS
  unannounce), with a 10-second SIGKILL fallback if teardown ever hangs.
  The shutdown trail is visible at the default `log_level`
  (`received signal, shutting down` → `stopping eebusd (SIGTERM, 10s
  shutdown budget)` → `eebusd stopped (shutdown)` → `add-on shutdown
  complete (elapsed=…)`), and a stop must complete without
  `s6-svwait: fatal: timed out`.
- Write commands documentation: the scheduled-vs-manual zone behaviour
  validated on a Saunier Duval SR940 — setpoint writes apply in manual
  mode; in scheduled ("programmé") mode the gateway's planner governs the
  zone (the vendor app's temporary "boost" override is not an EEBUS
  feature), and a setpoint below the room's current temperature produces no
  heating call by design. Also repairs the use-case table in DOCS.md, whose
  header and separator rows had been lost in an earlier channel migration.

### Changed

- Upstream EEBUS library release train, superseding the open Dependabot PRs
  [#64](https://github.com/tbazire/homeassistant-addons/pull/64) and
  [#65](https://github.com/tbazire/homeassistant-addons/pull/65). Those PRs
  are not mergeable as-is: they only partially refresh `eebusd/vendor/` (no
  `modules.txt`, no `zeroconf/v3` tree), which fails the vendored Docker
  build (`GOFLAGS=-mod=vendor` errors on inconsistent vendoring). This
  release does the full bump — `go get`, `go mod tidy`, `go mod vendor` —
  plus the small daemon adaptation below:
  **`github.com/enbility/ship-go` → v0.7.0** and
  **`github.com/enbility/spine-go` → v0.8.0** in `eebusd` and the vendored
  `eebus-go` fork (spine 0.8.0 requires ship 0.7.0 via MVS — the two bumps
  are inseparable), with transitives `zeroconf/v3` v3.0.0, `go-avahi`
  v1.1.0, `miekg/dns` v1.1.73, `x/net` v0.58.0, `x/sync` v0.22.0,
  `x/sys` v0.47.0. The fork snapshot already used the spine 0.8.0 APIs, so
  neither `eebus-go` nor `eebusd` needed any functional change; vet + full
  test suites pass unchanged.
- The daemon pins the SHIP mDNS provider to Go zeroconf
  (`MdnsProviderSelectionGoZeroConfOnly`): ship-go 0.7.0 prefers avahi/dbus
  when available, and the container has neither — pinning avoids a failing
  avahi attempt (and log noise) on every start.

## [0.6.0] - 2026-11-25

Migration of the dev channel (`0.13.0-dev` + `0.13.1-dev`, validated on a
real device) to the production add-on.

### Fixed

- **Automatic recovery from the SHIP "double connection" loop**
  ([#57](https://github.com/tbazire/homeassistant-addons/issues/57), Buderus
  MX400). Some devices keep a wedged stale SHIP session and reject every
  reconnection attempt with the websocket close code 4201 ("Double
  connection") — entities stay frozen and pairing loops every few minutes,
  and until now only a manual add-on restart cured it. Close-4201 pairing
  rejections are now counted per SKI (warn log `SHIP double connection close
  (4201) from <ski> (occurrence 1/2) …`); two rejections within 10 minutes
  tear the SHIP stack down cleanly and exit the daemon non-zero
  (`unrecoverable condition — restarting daemon: SHIP double-connection loop
  with <ski> …`), so the bridge supervisor brings it back with a fresh stack
  (2–30 s backoff) — the same reset that used to require a manual restart,
  automated. If the loop survived repeated daemon restarts, the existing
  escalation still ends in a full add-on restart. The counter clears on a
  successful pairing or a working connection, and rejections further apart
  than 10 minutes count as separate incidents, so only an actual ongoing
  loop triggers the restart. Our own stack never sends 4201 (double
  connections are resolved per SHIP 12.2.2 with a normal close), so the
  detection cannot fire on our own behaviour.

### Security

- **`golang.org/x/net` v0.27.0/v0.50.0 → v0.55.0** in all three modules
  (eebusd, vendored eebus-go, bridge), clearing every open Dependabot alert
  on the production manifests: GHSA-5cv4-jp36-h3mw / CVE-2026-25680 (HTML
  parser DoS, fixed in 0.55.0) plus, for the bridge's older v0.27.0,
  GHSA-qxp5-gwg8-xv66 / CVE-2025-22870 (proxy bypass via IPv6 Zone IDs) and
  GHSA-vvgc-356p-c3xw / CVE-2025-22872 (tokenizer XSS). The bridge imports
  x/net only through paho's proxy support and never parses HTML, so none of
  the vulnerable code paths are reachable — the bump removes the whole
  vulnerable version range. **This moves the Go toolchain to ≥ 1.25.0**
  (x/net v0.55.0's own requirement): the Docker builder stages move
  `golang:1.24-alpine` → `golang:1.25-alpine` and the go directives of all
  three modules move to `go 1.25.0`; eebusd's `vendor/` tree is refreshed.
- **`github.com/eclipse/paho.mqtt.golang` v1.5.0 → v1.5.1** in the bridge.
  Fixes GHSA-32fw-gq77-f2f2 / CVE-2025-10543: strings longer than 65535
  bytes could be incorrectly encoded in MQTT packets. Practical exposure is
  low (our payloads are small JSON states), but paho is the one library that
  talks to an untrusted-adjacent network (the broker), so the fix is
  warranted.

## [0.5.1] - 2026-11-01

Migration of the dev channel (`0.12.0-dev`, validated on a real device) to the
production add-on. Diagnosed from the debug logs of
[#52](https://github.com/tbazire/homeassistant-addons/issues/52) (Vaillant
VR921): the bridge kept publishing every poll tick, but one data point was the
device itself reporting a placeholder number — room temperature = 0 with
`valueState=error` on every read — which surfaced as a false 0 °C in Home
Assistant, while a valid tank temperature legitimately sat still for hours.
Together with the retained states below, "the sensors only update once" and
"sensors show unknown after a restart" both get structurally addressed.

### Fixed

- **Measurements the device reports as invalid are no longer published.**
  SPINE qualifies every value with a `valueState` (`normal`, `outOfRange`,
  `error`); the exporter used to ignore it and forwarded the raw number, so a
  device-flagged-bad 0 became a real-looking 0 °C sensor in HA. Values whose
  state is not `normal` are now dropped before the NDJSON export (debug log:
  `skip measurement id=… valueState=…`); values without a state qualifier are
  still published (backward compatible).

### Changed

- **Sensor state messages are now published with MQTT retain.** Discovery
  configs already were; states now persist in the broker too, so Home
  Assistant (or any subscriber) restores the last known value immediately
  after a HA/broker restart or reconnect instead of showing `unknown` until
  the next poll tick. Transient events (`bridge/command_result`, bridge
  status) deliberately stay unretained. Note: once retained, the last value
  of a sensor stays visible even if the add-on is later removed without
  clearing its topics.

## [0.5.0] - 2026-10-18

Migration of the dev-channel reconnect fix (`0.11.0-dev`) to the production
add-on, plus add-on store branding. Fixes the frozen-entities bug reported on
both channels: after a few days of uptime, the Home Assistant entities stopped
updating while the EEBUS exchange with the device itself stayed visibly alive
in the logs, and only an add-on restart brought the values back — until the
next occurrence.

The root cause is in the daemon's scanner, not in the MQTT path: spine-go
builds a **fresh remote device object on every SHIP (re)connection** and
re-fires `EntityChange+Add` for every entity, but the scanner kept its per-SKI
scan state forever, bound to the *previous* generation's entity objects. The
trigger is any SHIP reconnection: a device reboot, a router/DHCP renewal, a
network blip — hence "works for days, then freezes".

### Added

- **Add-on branding**: `icon.png` (128×128) and `logo.png` (256×256), built
  from the official [EEBUS](https://www.eebus.org) round logo, so the add-on
  shows the EEBUS identity in the Home Assistant add-on store. Store assets
  are read from the repository by the Supervisor store cache — no reinstall
  is needed for them to appear.

### Fixed

- **Scanner state is now rebound on reconnection.** The tracker (feature
  helpers, failed-request cache) is dropped when the connection ends
  (`DeviceChange+Remove`, which spine-go fires for *every* disconnection,
  even a failed handshake) and rebuilt on the next connection. Before the fix,
  reads kept targeting the closed SHIP connection (failing silently at debug
  level) and renders kept replaying the stale cache — eebusd kept emitting
  NDJSON with unchanged values, the bridge kept publishing them, so entities
  froze with no error anywhere. A generational check (pointer identity of the
  remote device) makes a late disconnect event unable to wipe state a newer
  connection already rebuilt (spine-go dispatches application events
  asynchronously), and a defensive rebind also runs when a connection becomes
  active.
- **Per-entity pollers are replaced instead of leaked.** A poller goroutine
  was started for every `EntityChange+Add` event and only ever stopped by
  process shutdown: each reconnection leaked one poller per entity, ticking
  against the dead generation. Pollers are now registered per
  (SKI, entity address): starting a new one cancels and replaces the previous,
  and a disconnect stops exactly the superseded generation's pollers — never
  those of a reconnection already in flight.

## [0.4.0] - 2026-09-24

Migration of the dev channel (validated up to `0.10.0-dev` on a real device)
to the production add-on. Adds the nine EEBUS HVAC use cases (domestic hot
water + room heating), read and write, grafted from the
[volschin/eebus-go](https://github.com/volschin/eebus-go) fork (same spine-go/
ship-go pins as our vendored tree, so the graft stays confined to `eebus-go`).
Everything HVAC is off by default behind `write.hvac_enabled`.

### Added

- **HVAC read use cases** (opt-in via `write.hvac_enabled`, see below):
  `ma/mdt` (DHW temperature), `ma/mdsf` (DHW operation mode + one-time overrun
  state), `ma/mot` (outdoor temperature), `ma/mrt` (room temperature) and
  `ma/mrhsf` (heating operation mode). Their values surface as semantic
  sensors through the existing `uc_signal` plumbing, next to the generic
  measurement sensors (which remain the fallback surface).
- **HVAC write use cases**: `ca/cdt` (DHW target temperature), `ca/cdsf` (DHW
  operation mode), `ca/crht` (room heating setpoint) and `ca/crhsf` (heating
  mode). Each is a self-contained `writes/hvac` module following the OHPCF/LPC
  pattern; the dispatcher re-validates the remote's use-case announcement
  before every write.
- **`water_heater` entity for DHW circuits.** The bridge composes the CDT
  target temperature, the CDSF operation mode and the MDT/MDSF read signals
  of a `DHWCircuit` entity into a single Home Assistant `water_heater`
  (current temperature, target temperature with the device-advertised
  min/max/precision, operation modes). Composition is keyed on the SPINE
  entity type — no brand, model or SKI logic anywhere.
- **Climate-style controls for HVAC rooms.** A `select` for the heating mode
  (auto/on/off/eco — rendered as a `switch` when the supported set is exactly
  on/off) and a `number` for the room setpoint, plus the semantic temperature
  sensors. A full `climate` entity is deliberately not synthesized: the
  select/number decomposition maps 1:1 onto the SPINE model.
- **New option `write.hvac_enabled`** (default `false`). Gates the whole HVAC
  set — the four write use cases AND the five read use cases — so the entity
  surface only changes when the user opts in. With the toggle off (or
  `write.enable` off) nothing HVAC registers: no entity, no topic, no
  announcement.
- **Command wire `text` payload.** The NDJSON `command` line gains an optional
  `text` field carrying string payloads (operation modes) alongside the
  numeric `value`; the bridge routes HA `…/mode/cmd` topics to `<uc>.set`.

### Changed

- Vendored `eebus-go`: merged the fork's upstream fixes — the client (EG)
  side now ignores the remote's `UseCaseAvailable=false` flag per
  SPINE-TS-UCD-01 (TC_SPINE_RTC_003), and the GCP MGCP use case matches
  `MonitoringAppliance` actor types. Our local `GetRawData` measurement
  extension is preserved. Tests: 35 packages green.

### Notes

- HVAC sensor coverage varies per vendor: which measurement descriptions a
  device announces (e.g. flow/return temperature scopes) determines which
  semantic sensors appear. Run with `log_level: debug` and check the
  `desc id=… type=… scope=…` inventory lines if a sensor you expect is
  missing.
- The one-time DHW overrun controls (CDSF scenarios 2/3) are exposed
  read-only for now (sensor via MDSF); start/stop controls may follow after
  user feedback.

## [0.3.0] - 2026-08-29

Migration of the dev channel (validated up to `0.9.0-dev` on a real device)
to the production add-on. The add-on is no longer read-only: an opt-in control
channel lets Home Assistant drive compatible devices. Security posture is
raised to match the dev channel (non-root daemon, custom AppArmor profile).

### Added

- **Write/control channel (off by default).** Setting `write.enable: true`
  opens an opt-in control channel so Home Assistant can act on the device.
  Each use case has its own security toggle (`write.lpc_enabled`,
  `write.ohpcf_enabled`, both default `false`) — a use case is bound,
  announced and exposed only when its toggle is on. The dispatcher validates
  device compatibility before every write; command topics are subscribed
  individually (no wildcards).
- **OHPCF use case (heat-pump compressor flexibility).** One HA `button` per
  action (`schedule` / `pause` / `resume` / `abort`, filtered by device
  capability) plus a read-only `process_state` sensor carrying the raw SPINE
  state, and 8 read-only sensors (requested/max power, start time, min run/
  pause durations, is_pausable / is_stoppable, is_available).
- **LPC use case (limitation of power consumption).** A `number` entity (W)
  to cap the consumption of any controllable system exposing `LoadControl`
  (heat pumps, wallboxes, inverters, batteries); 0 clears the limit. The
  slider is bounded by the device's nominal max when advertised, with a
  configurable fallback (`write.lpc_max_limit_w`, default 25000 W). Four
  read-only sensors (consumption_limit, failsafe_power_limit, nominal_max,
  failsafe_duration_min).
- **External MQTT broker support** (`mqtt.host`, `mqtt.port`, `mqtt.user`,
  `mqtt.password`, `mqtt.ssl`), resolving
  [#40](https://github.com/tbazire/homeassistant-addons/issues/40). Setting
  `mqtt.host` connects to that broker instead of the Supervisor-discovered
  one; `mqtt.ssl: true` switches to TLS (`ssl://`, system CA store, typically
  port 8883). Home Assistant's MQTT integration must target the same broker.
- **MQTT traffic logging.** With `log_level: debug` (or `trace`), every
  message exchanged with the broker is logged: outgoing publishes
  (`mqtt publish` with topic, payload, retain), incoming commands
  (`mqtt recv`), subscriptions (`mqtt subscribe`) and deliberately-skipped
  states (`state publish skipped`).
- **New production defaults.** `log_level: warning`, `poll_interval: 30`,
  `eebusd.brand: HomeAssistant`, `eebusd.model: BridgeHA`. Existing installs
  keep their configured values; the defaults apply to fresh installs (or
  after resetting options).

### Security

- **The daemon now runs as a non-root user** (`eebus`, uid/gid 911).
  s6-overlay's `/init` still starts as root (supervision + reading
  `/data/options.json`, written `0600 root:root`), but `run.sh` drops to
  `eebus` via `s6-setuidgid` before exec-ing `eebus-bridge`.
- **Custom AppArmor profile (`apparmor.txt`)** replacing HA's generic
  default. Grants only s6-overlay supervision paths, the TLS CA bundle,
  TCP/UDP networking, `/data`, and the privilege-drop capabilities.
- The repository-root `SECURITY.md` now matches this posture (its
  "non-root, AppArmor default profile" claim predates the migration).

### Fixed

- MQTT subscriptions are re-applied on reconnect (paho does not remember
  them with auto-reconnect enabled; a command topic subscribed before a
  network blip would silently stop firing).
- NDJSON lines can no longer interleave under concurrent emission (single
  atomic write per line, serialized by a mutex) — the root cause of
  occasional `WARN ndjson: skipping unparseable line` and missing sensors.
- The LPC `consumption_limit` sensor refreshes to 0 after the limit is
  cleared (it used to keep its last value indefinitely).
- Write use-case toggles reach the daemon correctly (bool flags are emitted
  as single `-flag=value` tokens).

## [0.2.0] - 2026-07-26

### Fixed
- **Measurements pushed without a matching description are no longer hidden.**
  This was the root cause of "only a few sensors show up" observed on some
  EEBUS devices (confirmed on a Saunier Duval VR920 heat pump). The vendored
  `eebus-go` `MeasurementCommon.GetDataForFilter` bails with
  `ErrDataNotAvailable` as soon as `MeasurementDescriptionListData` is empty —
  even when raw `MeasurementListData` values are present in the SPINE cache
  (e.g. pushed by the device via a subscription before, or without, their
  descriptions). Added a new `GetRawData()` method that reads
  `MeasurementListData` directly via `featureDataCopyOfType`, bypassing the
  description gate. `renderMeasurementsJSON` / `printMeasurements` now use it,
  so every value present in the cache is published, even without a matching
  description. A measurement `value` of `0` is now correctly serialized
  (previously `omitempty` dropped it and the bridge discarded the line).
- **Per-MeasurementId backfill of values the broad read does not return.**
  Some EEBUS devices reply to a broad `RequestData(nil, nil)` with only a
  subset of the declared measurements — typically the last value that changed
  — even though their `MeasurementDescriptionListData` declares many more.
  Added `backfillMissingMeasurements`: after the broad read, the scanner
  iterates the declared descriptions and, for each `MeasurementId` whose value
  is NOT already cached, issues a targeted `RequestData` with a selector
  pinned to that id. Cheap when the broad read already returned everything
  (no missing ids ⇒ no extra requests); necessary when it did not.
- **SHIP transport logs no longer pollute the NDJSON stream in `-json` mode.**
  Raw SHIP/WebSocket frame dumps emitted by `ship-go` (`websocket.go`,
  `Trace("Send:"/"Recv:", ski, text)`) via the logger wired into
  `service.SetLogging` were going to `os.Stdout` (the default), interleaving
  with the NDJSON data stream and triggering `WARN ndjson: skipping
  unparseable line` in the bridge on every `Send`/`Recv`. The logger is now
  redirected to the same destination as the other loggers (`stderr` in
  `-json` mode). This also closes a minor information-disclosure vector: those
  traces dump the SKI and raw message fragments.

### Added
- **Diagnostic logging for "missing metrics" reports.** Two improvements that
  make it possible to tell, from the add-on log alone, whether a metric the
  device's own app shows is actually exposed over SPINE:
  - `HandleEvent` now logs the entity address and entity type on every SPINE
    event (previously only `entity=<bool>`, which hid WHICH entity a
    `measurementListData` arrived on).
  - `renderMeasurementsJSON` now logs every description the device declares
    (`id=X type=... commodity=... scope=... unit=...`) at debug level, not
    just the count — showing exactly what the device exposes over SPINE, even
    measurements that have no value yet.

## [0.1.3-dev] - 2026-07-20

### Fixed
- Ajout d'une fonction de normalisation des unité de mesure

## [0.1.2-dev] - 2026-07-20

Passage en dev suite à de nombreux bug
### Fixed
modification de la generation des fichier json

## [0.1.2] - 2026-07-20

### Fixed
- correction du fichier de configuration "config.yaml" manque map:

## [0.1.1] - 2026-07-20

### Fixed
- Correxiton de la syntaxe Dockerfile

## [0.1.0] - 2026-07-19

### Added
- **EEBUS Bridge** add-on: pairs with any EEBUS device on the local network
  and exposes its measurements as Home Assistant sensors via MQTT discovery.
- `eebusd` daemon (Go): SHIP/SPINE/mDNS, auto-pairing of discovered devices,
  dynamic entity discovery via SPINE events, NDJSON export on stdout
  (`device`, `manufacturer`, `configuration`, `measurement`, `diagnosis` kinds).
- `eebus-bridge` (Go): consumes the NDJSON stream from `eebusd`, publishes
  Home Assistant MQTT discovery messages and sensor states.
- Multi-arch Docker image (aarch64, amd64, i386), signed with
  Cosign (keyless OIDC).
- Configuration via Home Assistant options (no hardcoded secrets).
- Non-root runtime, host networking (justified by mDNS + inbound SHIP),
  AppArmor left to HA's internal profile.

### Security
- No secrets, certificates or private keys in the image or repository.
- MQTT credentials resolved from the HA Supervisor by default.
- SHIP pairing secret optional, stored as an HA `password` option.
- Persistent state scoped to `/data`.

[Unreleased]: https://github.com/tbazire/homeassistant-addons/compare/v0.7.0...HEAD
[0.7.0]: https://github.com/tbazire/homeassistant-addons/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/tbazire/homeassistant-addons/compare/v0.5.1...v0.6.0
[0.5.1]: https://github.com/tbazire/homeassistant-addons/releases/tag/v0.5.1
[0.5.0]: https://github.com/tbazire/homeassistant-addons/releases/tag/v0.5.0
[0.4.0]: https://github.com/tbazire/homeassistant-addons/releases/tag/v0.4.0
[0.3.0]: https://github.com/tbazire/homeassistant-addons/releases/tag/v0.3.0
[0.2.0]: https://github.com/tbazire/homeassistant-addons/releases/tag/v0.2.0
[0.1.3-dev]: https://github.com/tbazire/homeassistant-addons/releases/tag/v0.1.3-dev
[0.1.2-dev]: https://github.com/tbazire/homeassistant-addons/releases/tag/v0.1.2-dev
[0.1.2]: https://github.com/tbazire/homeassistant-addons/releases/tag/v0.1.2
[0.1.1]: https://github.com/tbazire/homeassistant-addons/releases/tag/v0.1.1
[0.1.0]: https://github.com/tbazire/homeassistant-addons/releases/tag/v0.1.0
