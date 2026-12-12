<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- SPDX-FileCopyrightText: 2026 Tommy Bazire -->

# EEBUS Bridge (Dev) — Test checklist

Manual validation procedure for the **development channel**. Use this before
cutting a `dev-v*` release tag.

Legend: `[ ]` to do · `[x]` done · `[!]` skipped with justification.

## 1. Static checks (CI-mirrored)

- [ ] `python3 eebus_bridge_dev/tests/test_config_validation.py` passes.
- [ ] `cd eebus_bridge_dev/eebusd && go vet ./... && go test ./...` pass.
- [ ] `cd eebus_bridge_dev/bridge  && go vet ./... && go test ./...` pass.
- [ ] `yamllint -c .yamllint.yaml .` is clean.
- [ ] Every source file has `SPDX-License-Identifier: Apache-2.0`.
- [ ] No file under `certs/`, no `*.key`, `*.crt`, `*.pem`, `.env` is tracked:
      `git status --ignored` shows them as ignored.

## 2. Local Docker build

- [ ] `docker build --build-arg BUILD_FROM=ghcr.io/home-assistant/amd64-base:3.21 -t eebus-bridge-dev:local eebus_bridge_dev/` succeeds.
- [ ] `docker inspect eebus-bridge-dev:local` shows label
      `org.opencontainers.image.licenses=Apache-2.0`.
- [ ] The container starts and reaches the SHIP announcement (log line
      `service started on port 4711 (CEM)` appears).

## 3. Mutually-exclusive with production

- [ ] The **production** EEBUS Bridge add-on is **stopped** before starting
      this dev channel (same SHIP port 4711, same MQTT ClientID, same
      discovery topics).
- [ ] Only one of the two add-ons is running at any time.

## 4. Pairing with a real device

Tested device / model: ____________________   Date: __________

- [ ] With `pairing.auto_accept = true`, the device discovers `eebusd`.
- [ ] Confirming on the device's UI completes pairing
      (`pairing COMPLETED with <ski>` in logs).
- [ ] Setting `pairing.auto_accept = false` and restarting does **not** break
      the pairing (cert reused from `/data`).

## 5. MQTT discovery

- [ ] `mosquitto_sub -t 'homeassistant/sensor/eebus_bridge/#' -v` shows one
      discovery message per measurement, retained.
- [ ] **States are retained (0.12.0-dev):** a fresh
      `mosquitto_sub -t 'eebus/#/…/state' -v` (or a HA core restart) delivers
      every sensor's last value immediately, without waiting for a poll tick.
- [ ] **Error-state values skipped (0.12.0-dev):** a data point the device
      reports with `valueState=error` produces no state publish (debug log:
      `skip measurement id=… valueState=error`) and its sensor stays
      `unknown` instead of showing a false value. Requires a device that
      actually reports an invalid data point (e.g. VR921 room temperature);
      skip if the device reports everything `normal`.
- [ ] One HA **device** appears per EEBUS gateway, with correct brand/model.
- [ ] Each sensor has a stable `unique_id` (survives restart, no duplicates).
- [ ] With no `mqtt.host` set, the broker is auto-discovered from the
      Supervisor and the log shows `MQTT broker auto-discovered from Supervisor`.
- [ ] External broker (issue #40): setting `mqtt.host`/`port`/`user`/
      `password` connects to that broker instead (log shows `Using external
      MQTT broker from configuration`); discovery + states arrive on it.
- [ ] External broker over TLS: `mqtt.ssl: true` + port `8883` connects
      successfully (system CA store).
- [ ] Wrong `mqtt.host` credentials: the add-on retries for ~30s then fails
      with a clear `broker unreachable` error (s6 restarts it).

## 6. State publishing

- [ ] `mosquitto_sub -t 'eebus/#' -v` shows state updates.
- [ ] With `log_level: debug`, the add-on log shows a `mqtt publish` line
      (topic + payload) for every state and discovery message sent, matching
      what `mosquitto_sub` receives.
- [ ] With `log_level: debug`, pressing an OHPCF button shows a `mqtt recv`
      line for the command topic, and `state publish skipped` lines appear
      only for components without state (buttons).
- [ ] Setting `poll_interval = 0` stops proactive pulls but pushed values still
      arrive (if the device pushes).
- [ ] Setting `poll_interval = 30` resumes periodic updates within ~30s.

### Sensor update cadence & force_update (0.14.0-dev, issue #73)

The observed behavior: HA sensor timestamps move only when the device
produces a NEW value (60s on most HVAC gateways) even though the add-on
publishes at poll cadence — HA ignores identical states. Validated on the
Saunier Duval SR940.

- [ ] Default (`sensors.force_update: false`): discovery payloads contain NO
      `force_update` key (check
      `mosquitto_sub -t 'homeassistant/sensor/eebus_bridge/#' -v`).
- [ ] With `sensors.force_update: true`, every `sensor` discovery payload
      carries `"force_update":true`, and sensor `last_updated` in HA moves at
      poll cadence even when values stay identical (compare two poll ticks
      with unchanged temperature).
- [ ] `binary_sensor` payloads never carry the key (HA's binary_sensor has no
      such option) and behave unchanged.
- [ ] Reverting to `false` and restarting removes the flag from new discovery
      payloads (entities return to HA's default dedup behavior).

## 7. HVAC use cases (0.10.0-dev, needs a real HVAC device)

Setup: `write.enable: true` **and** `write.hvac_enabled: true`. The device must
announce the HVAC use cases over SPINE (`DHWCircuit` / `HVACRoom` /
`TemperatureSensor` entities).

- [ ] **Off by default:** with `write.hvac_enabled: false` (or `write.enable:
      false`), pairing the same device produces EXACTLY the same entities as
      0.9.0-dev — no `water_heater`, no mode select/switch, no room setpoint
      number, and no `mdt/mdsf/mot/mrt/mrhsf` sensors. The generic temperature
      measurement sensors still appear (scanner fallback).
- [ ] **Non-HVAC device unchanged:** with `write.hvac_enabled: true`, pairing a
      device WITHOUT HVAC support (wallbox, VR920 without HVAC features)
      creates no HVAC entity.
- [ ] A `water_heater` entity appears per DHW circuit: current temperature
      (from `mdt`), target temperature with the device's min/max, and the
      supported operation modes.
- [ ] Setting the target temperature publishes on `…/cdt/value/cmd` and the
      device applies it (`command_result status=ok`); the water heater state
      follows on the next refresh.
- [ ] Changing the operation mode publishes on `…/cdsf/mode/cmd` and the mode
      state (fed by `mdsf/operation_mode`) follows.
- [ ] Per HVAC room: a mode `select` (or `switch` when only on/off is
      supported) and a setpoint `number` (°C, device range) appear; both
      control the device and reflect its state.
- [ ] Writing a setpoint while the DHW mode is unknown fails closed with a
      clean `command_result status=error` (never a guessed mode).
- [ ] Unsupported mode writes are rejected by the device with a visible
      `command_result status=error`.
- [ ] **Writes blocked when write off:** reverting `write.enable: false`
      removes every control entity and command topic (read signals included).
- [ ] **Description inventory (report it):** with `log_level: debug`, collect
      the `desc id=… type=… scope=… unit=…` lines and the `uc_signal` lines
      (`mdt/mdsf/mot/mrt/mrhsf`) — flow/return temperature scopes and overrun
      status values vary per vendor and drive the production mapping.

## 8. Restart resilience

- [ ] Restarting the add-on keeps all sensors (no duplicates, no orphan).
- [ ] Restarting the add-on keeps the pairing (no re-pair needed).
- [ ] Killing `eebusd` inside the container: the bridge restarts it (≤3x),
      then exits so s6 restarts the add-on.

### SHIP reconnection (0.11.0-dev, needs a real device — soak time)

The frozen-entities regression class: everything below must recover WITHOUT
restarting the add-on. `log_level: debug` makes the transitions visible.

- [ ] Reboot the EEBUS device (or power-cycle the router): the log shows
      `<<< remote service DISCONNECTED`, then `remote device generation gone:
      ski=… — scan state dropped for rebind`, then
      `>>> remote service CONNECTED`, and entity values resume on their own
      within a poll interval.
- [ ] After the reconnection, values keep refreshing long-term (no freeze
      after the first successful update on the new generation).
- [ ] `periodic poller start` appears once per entity per connection — not
      once per entity per poll tick, and not N times for N reconnections
      (poller replacement, not accumulation).
- [ ] Write commands still route after a reconnection (the write use cases
      resolve entities against the current generation).

### SHIP double-connection loop (0.13.0-dev, needs a device that actually reports it)

The Buderus-MX400-style failure (#57): the device holds a wedged stale
session and rejects every reconnection with `websocket: close 4201: Double
connection`. Requires such a device (or a way to wedge one); otherwise note
"not reproducible" and move on.

- [ ] While the device rejects with 4201, the log shows
      `SHIP double connection close (4201) from <ski> (occurrence 1/2) …`
      at warn level, and a second rejection within 10 min triggers
      `unrecoverable condition — restarting daemon: SHIP double-connection
      loop with <ski> …` followed by a bridge `starting eebusd`.
- [ ] The daemon comes back, pairing succeeds, and entities resume without
      any manual restart.
- [ ] A single 4201 (transient) does NOT restart the daemon — only the
      two-within-10-minutes signature does.
- [ ] A successful pairing or reconnection clears the counter: a later
      isolated 4201 stays at occurrence 1/2.

### EEBUS library train ship-go 0.7.0 / spine-go 0.8.0 (0.13.2-dev)

First release on the new upstream library versions — full end-to-end
revalidation, prioritizing everything the bump touches: the mDNS stack
(`zeroconf/v3`, provider pinned to Go zeroconf), TLS handshake hardening
(trusted fingerprint checks, session resumption disabled), SPINE partial
updates / heartbeats, and remote-device state across SHIP reconnections.

- [ ] Add-on start: the SHIP announcement appears
      (`service started on port 4711 (CEM)`) with NO avahi/dbus error noise
      and no AppArmor denials for dbus paths (provider is pinned to Go
      zeroconf; a failing avahi attempt would indicate the pin is lost).
- [ ] Pairing with a real device still completes end-to-end (the TLS
      hardening changed the handshake; a device rejected at fingerprint
      verification would show here).
- [ ] Discovery + all entity values resume correctly after pairing, and
      refresh on the next poll ticks (SPINE nested-field merge fix changes
      the update path for every data point).
- [ ] A device reboot recovers on its own without re-pairing (remote-device
      state is now dropped when SHIP replaces a connection — the 0.11.0-dev
      soak section above must still pass).
- [ ] Write use cases still route (target temperature, mode select) and the
      device applies them (`command_result status=ok`).
- [ ] Scheduled ("programmé") zone: a CRHT setpoint write is accepted
      (`ResultData 0`, `command_result status=ok`) but the gateway's planner
      keeps governing the zone, and the vendor app's temporary "boost" is
      not reachable via EEBUS. Switching the room to manual mode makes the
      write effective (validated on the Saunier Duval SR940).

## 9. Security posture

- [ ] No secret in the logs after a full run with `log_level: trace`.
- [ ] `pairing.secret`, MQTT password are never echoed.
- [ ] `/data/eebus/scanner.key` is mode `0600` inside the container.
- [ ] Daemon runs as non-root: inside the running container
      `ps -o user= -p $(pidof eebus-bridge)` shows `eebus` (not `root`),
      and `id eebus` reports uid 911. `/init` and the `run.sh` startup bits
      legitimately run as root; only the daemon must be non-root.
- [ ] AppArmor custom profile is loaded and active:
      `docker inspect <id> --format '{{.AppArmorProfile}}'` shows
      `eebus_bridge_dev` (the add-on slug = the custom profile name, NOT HA's
      `default`), and `dmesg | grep -i apparmor | grep DENIED` shows no denials
      for the bridge/eebusd binaries during a full pairing + MQTT discovery
      cycle. If DENIED lines appear, the profile in `apparmor.txt` needs the
      corresponding rule (see the comment block at the top of that file).

## 10. Shutdown

- [ ] Stopping the add-on from HA sends SIGTERM, the add-on exits cleanly
      within `timeout` (30s).
- [ ] After stop, mDNS no longer announces the add-on (check with
      `avahi-browse -art | grep -i eebus`).

  > 0.13.3-dev: these two items finally hold — the bridge used to SIGKILL
  > the daemon on stop (exec.CommandContext default), skipping the teardown
  > entirely, which wedged the gateway's SHIP session and re-armed the 4201
  > double-connection loop on the next start. Watch for the daemon log line
  > `service shut down` on stop.
  >
  > 0.13.4-dev: the stop must ALSO complete without
  > `s6-svwait: fatal: timed out` — that line meant s6's 3 s legacy grace
  > (S6_SERVICES_GRACETIME) force-killed the bridge mid-teardown. The image
  > now grants 15 s. Expected warn trail at the default log level:
  > `received signal, shutting down` → `stopping eebusd (SIGTERM, 10s
  > shutdown budget)` → `eebusd stopped (shutdown)` → `add-on shutdown
  > complete (elapsed=…)`.
  >
  > 0.13.5-dev: the service is now NATIVE s6-rc (`/etc/s6-overlay/s6-rc.d/`,
  > like the official Grafana add-on) — device validation of 0.13.4 proved
  > the legacy layer never delivered SIGTERM to the bridge at all (no trail,
  > timeout, processes outliving the shutdown, add-on flagged errored). On
  > this build the full warn trail must appear at stop, s6 must NOT print
  > any `s6-svwait: fatal: timed out`, and the add-on must stop without the
  > error flag.
- [ ] MQTT LWT publishes `offline` (if configured).

## 11. Image signing (release only)

- [ ] `cosign verify ghcr.io/tbazire/eebus-bridge-dev:<version>` succeeds.

## Notes

Use this section for anything noteworthy observed during testing.
