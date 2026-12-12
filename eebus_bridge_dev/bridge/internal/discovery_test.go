// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 Tommy Bazire
//
// Tests for the EEBUS → HA mapping (pure logic, no MQTT).

package internal

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUniqueIDStableAndScoped(t *testing.T) {
	a := uniqueID("aaaabbbbccccddddeeee00001111222233334444", "3.1", "5")
	b := uniqueID("aaaabbbbccccddddeeee00001111222233334444", "3.1", "5")
	if a != b {
		t.Errorf("uniqueID not stable: %q vs %q", a, b)
	}
	// Different entity or id must produce a different uniqueID.
	c := uniqueID("aaaabbbbccccddddeeee00001111222233334444", "3.2", "5")
	d := uniqueID("aaaabbbbccccddddeeee00001111222233334444", "3.1", "6")
	if c == a || d == a {
		t.Errorf("uniqueID collision: %q %q %q", a, c, d)
	}
	// Different SKI must produce a different uniqueID.
	e := uniqueID("1111222233334444555566667777888899990000", "3.1", "5")
	if e == a {
		t.Errorf("uniqueID collision across SKIs")
	}
}

func TestEntitySafeReplacesDots(t *testing.T) {
	if got := entitySafe("3.1"); got != "3_1" {
		t.Errorf("entitySafe = %q, want 3_1", got)
	}
}

func TestOnManufacturerBuildsDevice(t *testing.T) {
	m := NewMapper("eebus", "homeassistant")
	d := m.OnManufacturer(&Manufacturer{
		Line:             Line{SKI: "aaaabbbbccccddddeeee00001111222233334444"},
		DeviceName:       "GeniaAir Mono",
		BrandName:        "Saunier Duval",
		SoftwareRevision: "1.2.3",
	})
	if d.Name != "GeniaAir Mono" || d.Manufacturer != "Saunier Duval" || d.SWVersion != "1.2.3" {
		t.Errorf("device not populated: %+v", d)
	}
	if len(d.Identifiers) != 1 || d.Identifiers[0] != "aaaabbbbccccddddeeee00001111222233334444" {
		t.Errorf("identifiers wrong: %v", d.Identifiers)
	}
}

func TestOnMeasurementFirstCallPublishesDiscovery(t *testing.T) {
	m := NewMapper("eebus", "homeassistant")
	ski := "aaaabbbbccccddddeeee00001111222233334444"
	// Pre-seed a device so the sensor attaches to it.
	m.OnManufacturer(&Manufacturer{Line: Line{SKI: ski}, BrandName: "Brand", DeviceName: "Model"})

	me := &Measurement{
		Line:  Line{SKI: ski, Entity: "3.1"},
		ID:    "5",
		Type:  "Power",
		Scope: "AC-Output",
		Unit:  "W",
		Value: ptrFloat(1234.5),
	}
	disc := m.OnMeasurement(me)
	if disc.Config == nil {
		t.Fatal("first call must publish discovery")
	}
	if disc.ConfigTopic == "" || !strings.Contains(disc.ConfigTopic, "homeassistant/sensor/eebus_bridge/") {
		t.Errorf("config topic wrong: %q", disc.ConfigTopic)
	}
	cfg, ok := disc.Config.(*HASensor)
	if !ok {
		t.Fatalf("config payload is %T, want *HASensor", disc.Config)
	}
	if cfg.UnitOfMeasurement != "W" || cfg.DeviceClass != "power" {
		t.Errorf("unit/class wrong: unit=%q class=%q",
			cfg.UnitOfMeasurement, cfg.DeviceClass)
	}
	if cfg.Device == nil || cfg.Device.Name != "Model" {
		t.Errorf("device not attached: %+v", cfg.Device)
	}
	if disc.StateValue == "" || !strings.Contains(disc.StateValue, "1234") {
		t.Errorf("state value wrong: %q", disc.StateValue)
	}
}

func TestOnMeasurementSecondCallSkipsDiscovery(t *testing.T) {
	m := NewMapper("eebus", "homeassistant")
	ski := "aaaabbbbccccddddeeee00001111222233334444"
	me := &Measurement{Line: Line{SKI: ski, Entity: "3.1"}, ID: "5", Value: ptrFloat(1)}
	m.OnMeasurement(me)
	disc := m.OnMeasurement(me)
	if disc.Config != nil {
		t.Errorf("second call must NOT publish discovery (already announced)")
	}
	if disc.StateValue == "" {
		t.Errorf("second call must still publish state")
	}
}

// TestOnMeasurementZeroValuePublishesState is the regression test for the
// "value=0 dropped" bug at the discovery layer: a measurement of exactly 0
// MUST still publish a state ("0"), otherwise the HA sensor would never see
// a real zero (idle power, empty counter, etc.).
func TestOnMeasurementZeroValuePublishesState(t *testing.T) {
	m := NewMapper("eebus", "homeassistant")
	ski := "aaaabbbbccccddddeeee00001111222233334444"
	m.OnManufacturer(&Manufacturer{Line: Line{SKI: ski}, BrandName: "Brand", DeviceName: "Model"})

	me := &Measurement{
		Line:  Line{SKI: ski, Entity: "3.1"},
		ID:    "7",
		Type:  "Power",
		Unit:  "W",
		Value: ptrFloat(0),
	}
	disc := m.OnMeasurement(me)
	if disc.Config == nil {
		t.Fatal("first call with value=0 must still publish discovery")
	}
	if disc.StateValue != "0" {
		t.Errorf("state value = %q, want \"0\"", disc.StateValue)
	}
}

// ptrFloat is a test helper that returns a pointer to v. Used to build a
// *float64 Measurement.Value without exposing a public constructor.
func ptrFloat(v float64) *float64 { return &v }

func TestDeviceClassAndStateClass(t *testing.T) {
	cases := []struct {
		typ, unit, wantDev, wantState string
	}{
		{"Power", "W", "power", "measurement"},
		{"Energy", "WH", "energy", "total_increasing"},
		{"Voltage", "V", "voltage", "measurement"},
		{"Current", "A", "current", "measurement"},
		{"Frequency", "HZ", "frequency", "measurement"},
		{"Unknown", "", "", "measurement"},
	}
	for _, c := range cases {
		if got := deviceClassFor(c.typ, c.unit); got != c.wantDev {
			t.Errorf("deviceClassFor(%q,%q) = %q, want %q", c.typ, c.unit, got, c.wantDev)
		}
		if got := stateClassFor(c.typ); got != c.wantState {
			t.Errorf("stateClassFor(%q) = %q, want %q", c.typ, got, c.wantState)
		}
	}
}

func TestUnitOfMeasurement(t *testing.T) {
	cases := map[string]string{
		"W":       "W",
		"WH":      "Wh",
		"KWH":     "kWh",
		"A":       "A",
		"C":       "°C",
		"PERCENT": "%",
		"FOOBAR":  "FOOBAR", // unknown passes through
	}
	for in, want := range cases {
		if got := unitOfMeasurement(in); got != want {
			t.Errorf("unitOfMeasurement(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatValue(t *testing.T) {
	cases := []struct {
		v    float64
		want string
	}{
		{1234.5, "1234.5"},
		{100, "100"},
		{0.5, "0.5"},
		{0, "0"},
	}
	for _, c := range cases {
		if got := formatValue(c.v, 0); got != c.want {
			t.Errorf("formatValue(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}

// TestForceUpdateFlag covers the sensors.force_update option (issue #73):
// with WithForceUpdate(true) every sensor discovery payload carries HA's
// "force_update" flag so identical states are still recorded as updates.
// Off by default, and binary_sensor payloads never carry it (HA's
// binary_sensor has no force_update option).
func TestForceUpdateFlag(t *testing.T) {
	ski := "aaaabbbbccccddddeeee00001111222233334444"
	me := &Measurement{
		Line:  Line{SKI: ski, Entity: "3.1"},
		ID:    "5",
		Type:  "Power",
		Scope: "AC-Output",
		Unit:  "W",
		Value: ptrFloat(1234.5),
	}

	// Default: flag absent (omitempty drops the key).
	m := NewMapper("eebus", "homeassistant")
	disc := m.OnMeasurement(me)
	cfg, ok := disc.Config.(*HASensor)
	if !ok {
		t.Fatalf("config payload is %T, want *HASensor", disc.Config)
	}
	if cfg.ForceUpdate {
		t.Error("default mapper must NOT set ForceUpdate")
	}

	// Opt-in: sensors carry it, binary sensors (uc signals) do not.
	mf := NewMapper("eebus", "homeassistant", WithForceUpdate(true))
	disc = mf.OnMeasurement(me)
	cfg, ok = disc.Config.(*HASensor)
	if !ok {
		t.Fatalf("config payload is %T, want *HASensor", disc.Config)
	}
	if !cfg.ForceUpdate {
		t.Error("WithForceUpdate(true) must set ForceUpdate on sensors")
	}

	sig := &UcSignal{
		Line:      Line{SKI: ski, Entity: "3.1"},
		UseCase:   "lpc",
		Signal:    "limit_active",
		ValueType: "boolean",
		Value:     "true",
	}
	bs, ok := mf.OnUcSignal(sig).Config.(*HABinarySensor)
	if !ok {
		t.Fatalf("boolean signal payload is %T, want *HABinarySensor", mf.OnUcSignal(sig).Config)
	}
	raw, err := json.Marshal(bs)
	if err != nil {
		t.Fatalf("marshal binary sensor: %v", err)
	}
	if strings.Contains(string(raw), "force_update") {
		t.Errorf("binary_sensor payload must never carry force_update: %s", raw)
	}
}
