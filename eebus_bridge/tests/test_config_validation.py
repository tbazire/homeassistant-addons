#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
# SPDX-FileCopyrightText: 2026 Tommy Bazire
#
# Static validation of the eebus_bridge add-on config.yaml.
#
# This is a security gate: it asserts that the add-on never asks for more
# permissions than necessary. Run with `python test_config_validation.py`
# (no test framework required — only the stdlib + PyYAML).
#
# Exit code 0 = all checks pass; 1 = at least one check failed.

import sys
from pathlib import Path

try:
    import yaml  # type: ignore
except ImportError:
    print("ERROR: PyYAML is required (pip install pyyaml)", file=sys.stderr)
    sys.exit(2)


REPO_ROOT = Path(__file__).resolve().parents[2]
ADDON_DIR = Path(__file__).resolve().parents[1]
CONFIG_PATH = ADDON_DIR / "config.yaml"
LICENSE_PATH = REPO_ROOT / "LICENSE"

# Permissions that would grant the add-on excessive host access. Each one is
# explicitly justified (or absent) in the security posture.
FORBIDDEN_KEYS = (
    "privileged",
    "full_access",
    "host_pid",
    "host_dbus",
    "host_ipc",
    "docker_api",
    "usb",
    "gpio",
    "uart",
    "device",
)

REQUIRED_ARCHES = ("aarch64", "amd64", "i386")

errors: list[str] = []


def check(cond: bool, message: str) -> None:
    status = "OK " if cond else "FAIL"
    print(f"  [{status}] {message}")
    if not cond:
        errors.append(message)


def main() -> int:
    print(f"Validating {CONFIG_PATH.relative_to(REPO_ROOT)}")

    if not CONFIG_PATH.is_file():
        print(f"FAIL: {CONFIG_PATH} does not exist", file=sys.stderr)
        return 1

    with CONFIG_PATH.open("r", encoding="utf-8") as f:
        cfg = yaml.safe_load(f)

    if not isinstance(cfg, dict):
        print("FAIL: config.yaml is not a mapping", file=sys.stderr)
        return 1

    # --- Required top-level fields --------------------------------------------------
    print("Top-level fields:")
    for key in ("name", "version", "slug", "description", "arch", "init",
                "startup", "boot", "host_network", "services", "options", "schema"):
        check(key in cfg, f"has '{key}'")

    # --- Slug / version consistency -------------------------------------------------
    print("Identity:")
    check(isinstance(cfg.get("slug"), str) and cfg["slug"] == ADDON_DIR.name,
          f"slug matches the add-on directory name (got {cfg.get('slug')!r}, "
          f"want {ADDON_DIR.name!r})")
    check(isinstance(cfg.get("version"), str) and cfg["version"],
          f"version is a non-empty string (got {cfg.get('version')!r})")

    # --- Architectures --------------------------------------------------------------
    print("Architectures:")
    arches = cfg.get("arch", [])
    check(isinstance(arches, list) and len(arches) == len(REQUIRED_ARCHES),
          f"declares all {len(REQUIRED_ARCHES)} arches")
    for a in REQUIRED_ARCHES:
        check(a in arches, f"supports {a}")

    # --- Security posture -----------------------------------------------------------
    print("Security posture (forbidden permissions):")
    for key in FORBIDDEN_KEYS:
        check(key not in cfg, f"does NOT request '{key}'")

    # init MUST be false (s6-overlay v3 base images).
    print("Lifecycle:")
    check(cfg.get("init") is False, "init is false (required by s6-overlay v3)")
    # host_network MUST be true (mDNS multicast + inbound SHIP TCP).
    check(cfg.get("host_network") is True,
          "host_network is true (required for EEBUS mDNS + inbound SHIP)")
    # AppArmor MUST be enabled (HA default profile). apparmor: false DISABLES
    # it entirely (a documentation error shipped before 0.7.0-dev: the comment
    # claimed "left to HA's internal profile", which is what apparmor: true
    # does). We set it explicitly to true so the add-on runs under HA's default
    # AppArmor profile (mandatory access control on top of the container).
    # Omitting the key also defaults to true, but we assert it is set explicitly
    # so it can never silently regress to false.
    check(cfg.get("apparmor") is True,
          "apparmor is true (HA default AppArmor profile enabled)")

    # --- Services ------------------------------------------------------------------
    print("Services:")
    services = cfg.get("services") or []
    check(isinstance(services, list) and any(
        isinstance(s, str) and s.startswith("mqtt") for s in services),
        "requires mqtt service discovery")

    # --- options / schema alignment ------------------------------------------------
    print("Options/schema alignment:")
    options = cfg.get("options") or {}
    schema = cfg.get("schema") or {}
    check(isinstance(options, dict) and isinstance(schema, dict),
          "options and schema are mappings")
    if isinstance(options, dict) and isinstance(schema, dict):
        # Every key in options must have a matching key in schema.
        for key in options:
            check(key in schema, f"option '{key}' has a schema entry")
        # Secret-bearing fields must use a password type in schema. The value
        # is never interpolated into the message: taint analysis (and prudence)
        # say do not echo anything read from a password-keyed field, even
        # though here it is only the schema type string.
        for sensitive in ("pairing.secret",):
            section, leaf = sensitive.split(".", 1)
            sec_section = schema.get(section) or {}
            if isinstance(sec_section, dict) and leaf in sec_section:
                leaf_type = sec_section[leaf]
                check(isinstance(leaf_type, str) and "password" in leaf_type,
                      f"'{sensitive}' schema is a password type")

    # --- MQTT broker options (issue #40) --------------------------------------------
    # run.sh reads mqtt.host/port/user/password/ssl from the add-on options to
    # override Supervisor broker discovery. If these fields are missing from the
    # schema, HA silently rejects them and the override branch is dead code —
    # exactly the regression reported in issue #40.
    print("MQTT broker options:")
    mqtt_schema = (schema.get("mqtt") or {}) if isinstance(schema, dict) else {}
    if isinstance(mqtt_schema, dict):
        check(isinstance(mqtt_schema.get("host"), str) and "str" in mqtt_schema["host"],
              "mqtt.host schema is a str type "
              f"(got {mqtt_schema.get('host')!r})")
        check(isinstance(mqtt_schema.get("port"), str) and "port" in mqtt_schema["port"],
              "mqtt.port schema is a port type "
              f"(got {mqtt_schema.get('port')!r})")
        check(isinstance(mqtt_schema.get("user"), str) and "str" in mqtt_schema["user"],
              "mqtt.user schema is a str type "
              f"(got {mqtt_schema.get('user')!r})")
        check(isinstance(mqtt_schema.get("password"), str)
              and "password" in mqtt_schema["password"],
              "mqtt.password schema is a password type")
        check(mqtt_schema.get("ssl") == "bool",
              "mqtt.ssl schema is bool "
              f"(got {mqtt_schema.get('ssl')!r})")

    # --- Write toggles (HVAC, issue: write.hvac_enabled) -----------------------------
    # Every per-use-case write toggle must exist in BOTH options and schema,
    # defaulting to false (opt-in). A missing schema entry would make HA
    # silently drop the user's hvac_enabled=true — the same class of regression
    # as issue #40 for the mqtt.* fields.
    print("Write toggles:")
    write_options = (options.get("write") or {}) if isinstance(options, dict) else {}
    write_schema = (schema.get("write") or {}) if isinstance(schema, dict) else {}
    if isinstance(write_options, dict) and isinstance(write_schema, dict):
        for toggle in ("lpc_enabled", "ohpcf_enabled", "hvac_enabled"):
            check(toggle in write_options,
                  f"write.{toggle} present in options")
            check(write_schema.get(toggle) == "bool",
                  f"write.{toggle} schema is bool "
                  f"(got {write_schema.get(toggle)!r})")
            check(write_options.get(toggle) is False,
                  f"write.{toggle} defaults to false (opt-in)")

    # --- Sensors options (force_update, issue #73) ------------------------------------
    # sensors.force_update must exist in BOTH options and schema, defaulting to
    # false (opt-in). A missing schema entry would make HA silently drop the
    # user's force_update=true — the same class of regression as issue #40 for
    # the mqtt.* fields.
    print("Sensors options:")
    sensors_options = (options.get("sensors") or {}) if isinstance(options, dict) else {}
    sensors_schema = (schema.get("sensors") or {}) if isinstance(schema, dict) else {}
    if isinstance(sensors_options, dict) and isinstance(sensors_schema, dict):
        check("force_update" in sensors_options,
              "sensors.force_update present in options")
        check(sensors_schema.get("force_update") == "bool",
              "sensors.force_update schema is bool "
              f"(got {sensors_schema.get('force_update')!r})")
        check(sensors_options.get("force_update") is False,
              "sensors.force_update defaults to false (opt-in)")

    # --- License file ---------------------------------------------------------------
    print("License:")
    check(LICENSE_PATH.is_file(), f"LICENSE exists at repo root")
    if LICENSE_PATH.is_file():
        text = LICENSE_PATH.read_text(encoding="utf-8")
        check("Apache License" in text and "Version 2.0" in text,
              "LICENSE contains Apache 2.0 header")

    # --- Conclusion -----------------------------------------------------------------
    print()
    if errors:
        print(f"FAIL: {len(errors)} check(s) failed:")
        for e in errors:
            print(f"  - {e}")
        return 1
    print("PASS: all checks passed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
