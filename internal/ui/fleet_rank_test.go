// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/trm42/smartview/internal/smart"
)

// TestFleetHealthSortsNoVerdictLast: a drive with no verdict cannot report the
// health metric, so it sorts after every graded drive whatever its device name.
func TestFleetHealthSortsNoVerdictLast(t *testing.T) {
	healthy := fixtureReport(t, "smart-sdb.json")
	noData := fixtureReport(t, "smart-sde-nodata.json")
	if !noVerdict(noData) || noVerdict(healthy) {
		t.Fatal("fixtures no longer give one no-verdict and one graded report")
	}

	// The healthy pair ties, and one of them names after the no-verdict drive.
	names := []string{"/dev/sda", "/dev/sdc", "/dev/sde", "/dev/sdz"}
	reports := map[string]*smart.Report{
		"/dev/sda": healthy,
		"/dev/sdc": fixtureReport(t, "smart-sdc-failing.json"),
		"/dev/sde": noData,
		"/dev/sdz": healthy,
	}
	devices := make([]smart.Device, len(names))
	for i, n := range names {
		devices[i] = smart.Device{Name: n, Protocol: "ATA"}
	}

	v := newFleetView(nil)
	v.activeID = "health"
	v.refresh(devices, reports, nil, nil, nil)

	got := make([]string, 0, len(names))
	for row := 1; row < v.table.GetRowCount(); row++ {
		// The device cell leads with the health glyph; the name is its last field.
		fields := strings.Fields(v.table.GetCell(row, 0).Text)
		if len(fields) == 0 {
			t.Fatalf("row %d has an empty device cell", row)
		}
		got = append(got, fields[len(fields)-1])
	}
	want := []string{"/dev/sdc", "/dev/sda", "/dev/sdz", "/dev/sde"}
	if !slices.Equal(got, want) {
		t.Errorf("health-sorted fleet rows = %v, want %v", got, want)
	}

	if val, ok := healthSection().rank(fleetRow{dev: devices[2], rep: noData}); ok {
		t.Errorf("no-verdict rank = (%v, true), want ok=false", val)
	}
}

// TestTemperatureRankPutsTheWorstGradeFirst: a drive past its own limit outranks a hotter one within its limits.
func TestTemperatureRankPutsTheWorstGradeFirst(t *testing.T) {
	rank := temperatureSection().rank
	hdd := &smart.Report{Device: smart.Device{Protocol: "ATA"}, Temperature: &smart.Temperature{Current: new(61), LimitMax: new(60)}}
	nvme := &smart.Report{Temperature: &smart.Temperature{Current: new(70), OpLimitMax: new(84), CriticalLimitMax: new(85)}}
	past, _ := rank(fleetRow{rep: hdd})
	within, _ := rank(fleetRow{rep: nvme})
	if past <= within {
		t.Errorf("rank: failing 61°C drive = %v, in-band 70°C drive = %v", past, within)
	}
	if _, ok := rank(fleetRow{rep: &smart.Report{}}); ok {
		t.Error("a drive with no reading should not rank")
	}
}
