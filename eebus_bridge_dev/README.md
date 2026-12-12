<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- SPDX-FileCopyrightText: 2026 Tommy Bazire -->

# EEBUS Bridge (Dev)

[![Channel](https://img.shields.io/badge/channel-dev-orange.svg)](./config.yaml)
[![Version](https://img.shields.io/badge/version-0.10.0--dev-41BDF5.svg)](./config.yaml)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](../LICENSE)

> ⚠️ **Development channel.** This add-on ships the same Go code as the
> production **[EEBUS Bridge](../eebus_bridge)**, but on a separate slug and
> image so users can preview upcoming changes. It is **mutually exclusive**
> with the production add-on (see below).

A generic EEBUS bridge for Home Assistant. It pairs with **any** EEBUS-capable
device on your local network — heat pumps, wallboxes, inverters, energy
managers — and exposes its measurements as native Home Assistant sensors via
**MQTT discovery**. No vendor-specific code, no hardcoded device IDs.

> Works with: Saunier Duval/Vaillant VR920, and any device implementing the EEBUS SHIP/SPINE standard.

## ⚠️ Mutually exclusive with the production add-on

The dev and production add-ons share the same internal identifiers by design:

- the **SHIP TCP port** `4711`,
- the **MQTT ClientID** `eebus-bridge`,
- the **HA discovery topic** namespace `homeassistant/sensor/eebus_bridge/#`,
- the default **MQTT state prefix** `eebus`.

If both add-ons run at the same time against the same broker and the same
EEBUS device, they will fight for the SHIP connection, kick each other off
the MQTT broker (duplicate ClientID), and overwrite each other's discovery
messages. **Only one of them can be active at a time.** Stop the production
add-on before starting this one (and vice-versa).

## How it works

```
┌───────────────┐   SHIP/SPINE    ┌──────────────────┐   MQTT    ┌──────────────┐
│ EEBUS device  │ ◄─────────────► │ eebus_bridge_dev │ ────────► │ Home Assistant
│ (heat pump…)  │   mDNS + TLS    │  (add-on, dev)   │  discovery│  (sensors)   │
└───────────────┘                 └──────────────────┘           └──────────────┘
```

1. `eebusd` announces itself as a CEM (Customer Energy Management System) on
   the network via mDNS.
2. It pairs with the EEBUS device(s) you authorize (or auto-discovers them).
3. It reads measurements, device info, configuration and diagnosis over SPINE.
4. `eebus-bridge` translates that into MQTT discovery messages.
5. Home Assistant automatically creates one **device** per EEBUS gateway, with
   one **sensor** per measurement (power, energy, current, voltage, …).

## Prerequisites

- A Home Assistant instance with the **Mosquitto broker** add-on (or any MQTT
  broker reachable from HA).
- An EEBUS-capable device on the **same LAN** as Home Assistant.
- The device must allow pairing with a new CEM (some devices limit the number
  of simultaneous pairings — consult its manual).
- The **production** EEBUS Bridge add-on must be **stopped** (see above).

## Installation

[![Open your Home Assistant instance and show the add add-on repository dialog with a specific repository URL pre-filled.](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Ftbazire%2Fhomeassistant-addons)

In Home Assistant, go to **Supervisor → Add-on Store → ⋯ → Repositories** and
add this repo: `https://github.com/tbazire/homeassistant-addons`.

The add-ons from this repository now appear in the store. Search for **eebus**
and install **EEBUS Bridge (Dev)**. Then:

1. Configure the add-on (see below).
2. Start it. The first start generates a SHIP certificate and persists it in
   `/data`; this certificate **must** survive restarts (keep backups enabled).

## Configuration

| Option | Type | Default | Description |
|--------|------|---------|-------------|
| `log_level` | enum | `info` | Log verbosity: `trace`, `debug`, `info`, `warning`, `error`. |
| `poll_interval` | int (seconds) | `60` | How often `eebusd` proactively re-reads each entity. `0` = subscription-only. |
| `sensors.force_update` | bool | `false` | Record a sensor update in HA on **every** publish, even when the value is unchanged (HA ignores identical states by default). See [Sensor update cadence](#sensor-update-cadence). |
| `pairing.auto_accept` | bool | `false` | Auto-trust any incoming pairing request. Insecure — enable only on a trusted network during first pairing. |
| `pairing.remote_ski` | hex (40 chars) | `""` | SKI of a specific device to pair with. Leave empty to rely on auto-discovery. |
| `pairing.secret` | password | `""` | Optional SHIP pairing secret (hex), enables listener pairing mode. |
| `eebusd.brand` | string | `EEBusBridge` | mDNS brand name announced by the add-on. |
| `eebusd.model` | string | `Bridge-1` | mDNS model name. |
| `eebusd.serial` | string | `bridge-0001` | Serial number. **Must be unique on the network.** |
| `eebusd.vendor` | string | `EBRG` | EEBUS vendor code (3+ characters). |
| `eebusd.port` | port | `4711` | Local TCP port for inbound SHIP connections. |
| `mqtt.prefix` | string | `eebus` | MQTT prefix for state topics. |
| `mqtt.discovery_prefix` | string | `homeassistant` | HA MQTT discovery prefix. |
| `mqtt.host` | string | `""` | External MQTT broker host. Leave empty to auto-discover the broker from the Supervisor (Mosquitto add-on). |
| `mqtt.port` | port | `1883` | External MQTT broker port (typically `8883` when `mqtt.ssl` is on). Only used when `mqtt.host` is set. |
| `mqtt.user` | string | `""` | Username for the external broker. Leave empty if unauthenticated. |
| `mqtt.password` | password | `""` | Password for the external broker. Only used when `mqtt.user` is set. |
| `mqtt.ssl` | bool | `false` | Connect to the external broker over TLS (`ssl://`, system CA store). |
| `write.enable` | bool | `false` | **Off by default.** When `true`, allows the add-on to send control commands to the device (e.g. schedule/pause a heat-pump compressor). See [Controlling devices](#controlling-devices-write-commands) below. |
| `write.use_cases` | string | `"auto"` | `"auto"` activates every write use case the device supports, or a comma-separated list to restrict (e.g. `"ohpcf"`). |
| `write.device_profile` | enum | `"auto"` | Restricts write discovery to a device family (`heatpump` / `evse` / `inverter` / `battery` / `generic`). `auto` trusts the device's own advertisement. |
| `write.hvac_enabled` | bool | `false` | Per-use-case toggle for the HVAC set (DHW circuit + HVAC room). Must be `true` for the `water_heater` entity and the climate-style room controls to appear. **Opt-in**, like `write.lpc_enabled` / `write.ohpcf_enabled`. |

By default the MQTT broker is resolved automatically from the Home Assistant
Supervisor (the Mosquitto add-on) — you do not need to configure anything.

### Sensor update cadence

The add-on publishes every value it reads **immediately** — each poll reply
and each device-pushed update goes to MQTT right away, with no throttling and
no publish interval of its own. `poll_interval` is the only proactive cycle.

If sensors in HA still appear to update more slowly than `poll_interval`
(e.g. every 60s with `poll_interval: 30`), that is Home Assistant, not the
add-on: HA ignores a state publish identical to the current one, so
`last_updated` only moves when the device produces a **new** value. Most HVAC
gateways (Vaillant, Saunier Duval…) refresh their measurements at their own
cadence — commonly 60s — no matter how often you poll them. Verify with
`mosquitto_sub -t 'eebus/#' -v` (or `log_level: debug`): publishes arrive at
poll cadence even between visible HA updates.

Enable `sensors.force_update` to make HA record every publish as an update.
Caveat: static sensors (serial, firmware) then also log an update at every
poll, which grows the recorder database.

### External MQTT broker

If you run your own MQTT broker outside Home Assistant (e.g. a dedicated
Mosquitto host or a cloud broker), set `mqtt.host` and optionally the
credentials. An explicit host always wins over Supervisor auto-discovery:

```yaml
mqtt:
  host: 192.168.1.50
  port: 1883
  user: eebus
  password: "your-secret"
  ssl: false
```

For a broker that requires TLS (typically port `8883`, most cloud brokers),
also set `ssl: true` — the connection then uses TLS with the system CA store.
Note: the MQTT integration in Home Assistant must be configured to talk to the
**same** broker, otherwise discovery messages will not reach your instance.

### First pairing

Most EEBUS devices require you to **approve** the new CEM on their side. The
typical procedure:

1. Start the add-on with `pairing.auto_accept = true` (only during pairing).
2. On the device's own UI, start "add a new energy manager" / "scan for CEM".
3. The device discovers `eebusd` via mDNS and asks you to confirm.
4. Confirm on the device. Pairing completes in a few seconds.
5. You can now set `pairing.auto_accept = false` and restart the add-on.

If you change `eebusd.serial` or delete the persistent `/data/eebus`
certificate, the device will see a *different* CEM and you will have to
re-pair. Keep backups.

## Security

- **No secrets in the image or repository.** All credentials are injected by
  Home Assistant at runtime.
- **MQTT credentials** are resolved from the Supervisor (Mosquitto add-on) by
  default, or from the add-on config for an external broker; never logged.
- **SHIP private key** is generated in the container at first start, stored in
  HA's private `/data`, mode `0600`, never logged.
- **Minimal permissions**: the only non-default permission is
  `host_network: true`, which is required by the EEBUS protocol (mDNS multicast
  + inbound SHIP TCP). See [`../SECURITY.md`](../SECURITY.md) for the full
  threat model.
- **Non-root daemon**: s6-overlay's `/init` starts as root (it must, to read
  `/data/options.json` which HA writes `0600 root:root`), but the service
  script drops to a dedicated unprivileged user `eebus` (uid `911`) via
  `s6-setuidgid` *before* exec-ing `eebus-bridge`. The daemon and its `eebusd`
  child never run as root. This is a dev-channel hardening ahead of the
  production add-on.
- **Custom AppArmor profile**: the add-on ships its own `apparmor.txt` (not HA's
  default). It is a tailored, single-profile policy granting only the s6-overlay
  supervision paths, the TLS CA bundle, TCP/UDP networking, `/data`, and the
  privilege-drop capabilities (`chown`/`setuid`/`setgid`) needed for the
  non-root startup phase. Deliberately no `net_bind_service` (SHIP port 4711 is
  >1024), no `net_raw`, no `sys_admin`. See [`apparmor.txt`](./apparmor.txt).
- **Container images are signed with Cosign** — verify with:
  ```
  cosign verify ghcr.io/tbazire/eebus-bridge-dev:0.1.0-dev
  ```

## Controlling devices (write commands)

By default this add-on is **read-only** (sensors only). Setting
`write.enable: true` opens an opt-in control channel so Home Assistant can
also **act** on the device.

The add-on is **generic**: it activates the write use cases the *device
itself* advertises over SPINE, not a hardcoded list. Four are shipped:

- **OHPCF** (heat-pump compressor flexibility): on a compatible heat pump
  (e.g. a Saunier Duval/Vaillant VR920 exposing the `SmartEnergyManagementPs`
  feature), one `button` per action (`schedule` / `pause` / `resume` /
  `abort`, filtered by device capability) plus a read-only `process_state`
  sensor and companion sensors (requested/max power, start time, minimal
  run/pause durations, pausable/stoppable).
- **HVAC** (domestic hot water + room heating, 0.10.0-dev): on devices
  exposing the EEBUS HVAC features, a `water_heater` entity is composed for
  each **DHW circuit** (current temperature, target temperature, operation
  mode) and climate-style controls for each **HVAC room** (operation mode via
  a `select` — rendered as a `switch` when only on/off is supported — plus the
  target temperature as a `number`). Semantic sensors (DHW/room/outdoor
  temperature, operation modes, one-time DHW overrun) appear alongside.
  Activation is pure standard EEBUS negotiation: the device must announce the
  use cases (`ma/mdt`, `ma/mdsf`, `ca/cdt`, `ca/cdsf`, …) via
  `UseCaseSupportData`; nothing brand-, model- or SKI-specific is involved.
  Requires `write.hvac_enabled: true` (reads and writes alike are opt-in;
  the generic measurement sensors remain as fallback).
- **LPC** (limitation of power consumption): on any controllable system that
  exposes the `LoadControl` feature (heat pumps, wallboxes, inverters,
  batteries, sub-meters), a `number` entity appears representing the active
  power limit in watts (W). Setting it caps the device's consumption; the
  entity reflects the device-reported limit. The slider's `max` reflects the
  device's nominal max when advertised, otherwise a fallback ceiling applies
  (`write.lpc_max_limit_w`, default 25000 W); the device rejects out-of-range
  values via SPINE. Read-only sensors (current
  consumption limit, failsafe power limit, nominal max, failsafe duration) are
  also exposed alongside it.

| Use case | Typical device | HA entity | Status |
|----------|----------------|-----------|--------|
| OHPCF | Heat pumps | `button` ×4 + `sensor` (process_state) | ✅ shipped |
| LPC | Heat pumps, wallboxes, controllable loads | `number` (W limit) | ✅ shipped |
| HVAC CDT/CDSF | DHW circuits (heat pumps, boilers) | `water_heater` (composed) | ✅ shipped (validated on device) |
| HVAC CRHT/CRHSF | HVAC rooms | `number` (setpoint) + `select`/`switch` (mode) | ✅ shipped (validated on device) |
| LPP | Inverters | `number` (W limit) | 🚧 planned |
| OPEV / OSCEV | Wallboxes | `number` / `select` | 🚧 planned |

Adding a use case is a self-contained module — the bridge and dispatcher pick
it up automatically, no code change required outside the module. See
[`DOCS.md`](./DOCS.md#write-commands-control-entities) for the full write
pipeline, the configuration knobs, and per-use-case details.

> ⚠️ Enabling write commands turns the add-on into a controller. Enable it
> only when you intend to control the device, and on a trusted network.

## Troubleshooting

| Symptom | Likely cause | Fix |
|---------|--------------|-----|
| No device discovered | mDNS blocked / wrong network | Check `log_level: debug`; ensure the device and HA are on the same L2 network; allow UDP 5353. |
| Pairing fails / denied | Device already has its max CEM count | Remove an old CEM on the device's UI, then retry. |
| Pairing lost after restart | Persistent `/data` was wiped | Restore from backup, or re-pair (a new cert was generated). |
| No sensors in HA | MQTT broker not available | Install the Mosquitto add-on, or set a broker in the add-on config. |
| MQTT client disconnected | Prod add-on is also running | Stop the production EEBUS Bridge add-on (mutually exclusive — see above). |
| Measurements stuck | Device is pull-only and `poll_interval = 0` | Set `poll_interval` to e.g. `60`. |
| Entities don't update (external broker) | Bridge and HA watch different brokers, or discovery prefix mismatch | Set `log_level: debug`: `mqtt publish` lines show every message sent. If they appear without errors, HA's MQTT integration must point at the same broker (and `discovery_prefix` must match). |
| Sensor updates appear slower than `poll_interval` | HA ignores identical states; the device only produces new values at its own cadence | Expected behaviour — see [Sensor update cadence](#sensor-update-cadence). Enable `sensors.force_update` to record every publish. |

For deeper diagnostics see [`DOCS.md`](./DOCS.md).

## Reporting bugs

This channel exists precisely to collect feedback on upcoming changes. If you
hit a bug or an unexpected behavior, please open an issue at
<https://github.com/tbazire/homeassistant-addons/issues> and mention that you
are running the **dev** channel (slug `eebus_bridge_dev`).

## License

Apache License 2.0 — see [`../LICENSE`](../LICENSE).
