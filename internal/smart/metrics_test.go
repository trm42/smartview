// SPDX-License-Identifier: GPL-3.0-or-later

package smart

import "testing"

func TestLeadingInt(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"9201 (189 58 0)", 9201, true},
		{"37 (0 21 0 0 0)", 37, true},
		{"  42", 42, true},
		{"", 0, false},
		{"n/a", 0, false},
	}
	for _, c := range cases {
		got, ok := LeadingInt(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("LeadingInt(%q) = (%d,%v), want (%d,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

// TestPowerMetrics pins the readings every drive type reports.
func TestPowerMetrics(t *testing.T) {
	cases := []struct {
		fixture string
		hours   int
		cycles  int
	}{
		{"smart-sda.json", 9438, 15},
		{"smart-sdb.json", 48893, 206},
		{"smart-nvme.json", 9361, 14},
		{"smart-apple-nvme.json", 787, 238},
		{"smart-860qvo.json", 8936, 3285},
		{"smart-990pro.json", 1508, 1009},
		{"smart-hfs512.json", 32394, 298},
		{"smart-sn730.json", 8574, 302},
		{"smart-st4000dm004.json", 12353, 3022},
		{"smart-wuh721414.json", 9343, 2119},
	}
	for _, c := range cases {
		r := parseFixture(t, c.fixture)
		if h, ok := r.PowerOnHours(); !ok || h != c.hours {
			t.Errorf("%s: PowerOnHours = (%d,%v), want (%d,true)", c.fixture, h, ok, c.hours)
		}
		if n, ok := r.PowerCycles(); !ok || n != c.cycles {
			t.Errorf("%s: PowerCycles = (%d,%v), want (%d,true)", c.fixture, n, ok, c.cycles)
		}
	}
}

// TestTempRange covers the ATA-only lifetime range and its absence on NVMe.
func TestTempRange(t *testing.T) {
	for _, c := range []struct {
		fixture  string
		min, max int
		ok       bool
	}{
		{"smart-sda.json", 23, 43, true},
		{"smart-sdb.json", 22, 50, true},
		{"smart-nvme.json", 0, 0, false},
		{"smart-apple-nvme.json", 0, 0, false},
	} {
		min, max, ok := parseFixture(t, c.fixture).TempRange()
		if ok != c.ok || min != c.min || max != c.max {
			t.Errorf("%s: TempRange = (%d,%d,%v), want (%d,%d,%v)",
				c.fixture, min, max, ok, c.min, c.max, c.ok)
		}
	}
}

// TestLifeUsedPercent checks the endurance fallback chain, down to an HDD with no indicator.
func TestLifeUsedPercent(t *testing.T) {
	for _, c := range []struct {
		fixture string
		pct     int
		ok      bool
	}{
		{"smart-nvme.json", 0, true},
		{"smart-apple-nvme.json", 3, true},
		{"smart-sda.json", 0, false}, // spinning disk: no endurance indicator
		{"smart-sdb.json", 0, false}, // SATA SSD without the Device Statistics log
	} {
		pct, _, ok := parseFixture(t, c.fixture).LifeUsedPercent()
		if ok != c.ok || pct != c.pct {
			t.Errorf("%s: LifeUsedPercent = (%d,%v), want (%d,%v)", c.fixture, pct, ok, c.pct, c.ok)
		}
	}
}

// TestSparePercent covers the NVMe health log and the Apple spare_available fallback.
// The Apple threshold of 99 is a real captured value.
func TestSparePercent(t *testing.T) {
	for _, c := range []struct {
		fixture  string
		pct, thr int
		src      WearSource
		ok       bool
	}{
		{"smart-nvme.json", 100, 10, WearHealthLog, true},
		{"smart-apple-nvme.json", 100, 99, WearHealthLog, true},
		{"smart-sda.json", 0, 0, 0, false},
	} {
		pct, thr, src, ok := parseFixture(t, c.fixture).SparePercent()
		if ok != c.ok || pct != c.pct || thr != c.thr || src != c.src {
			t.Errorf("%s: SparePercent = (%d,%d,%d,%v), want (%d,%d,%d,%v)",
				c.fixture, pct, thr, src, ok, c.pct, c.thr, c.src, c.ok)
		}
	}
}

// TestWearFallbackSource: a reading outside the NVMe health log says so, since only that log feeds a gauge.
func TestWearFallbackSource(t *testing.T) {
	r := &Report{
		EnduranceUsed:  &PercentValue{CurrentPercent: 3},
		SpareAvailable: &SpareAvailable{CurrentPercent: 80, ThresholdPercent: 10},
	}
	if _, src, ok := r.LifeUsedPercent(); !ok || src != WearFallback {
		t.Errorf("LifeUsedPercent source = %d,%v, want WearFallback", src, ok)
	}
	if _, _, src, ok := r.SparePercent(); !ok || src != WearFallback {
		t.Errorf("SparePercent source = %d,%v, want WearFallback", src, ok)
	}
}

// TestDataWritten pins each drive's source: an ATA drive with Device Statistics must prefer
// them over attribute 241, and the 850 EVO (no such log) is the approximate case.
func TestDataWritten(t *testing.T) {
	for _, c := range []struct {
		fixture string
		bytes   int64
		source  WriteSource
		approx  bool
	}{
		{"smart-sda.json", 30003609491 * 512, WriteSourceDeviceStats, false},
		{"smart-sdb.json", 15656703192 * 512, WriteSourceAttribute, true},
		{"smart-nvme.json", 14879302 * 512 * 1000, WriteSourceNVMe, false},
		{"smart-apple-nvme.json", 120469636 * 512 * 1000, WriteSourceNVMe, false},
		{"smart-860qvo.json", 63735047641 * 512, WriteSourceDeviceStats, false},
		{"smart-st4000dm004.json", 10274970554 * 512, WriteSourceDeviceStats, false},
		{"smart-wuh721414.json", 29720043120 * 512, WriteSourceDeviceStats, false},
		{"smart-990pro.json", 24781049 * 512 * 1000, WriteSourceNVMe, false},
		{"smart-hfs512.json", 47490453 * 512 * 1000, WriteSourceNVMe, false},
		{"smart-sn730.json", 77612568 * 512 * 1000, WriteSourceNVMe, false},
	} {
		w, ok := parseFixture(t, c.fixture).DataWritten()
		if !ok {
			t.Errorf("%s: DataWritten reported absent", c.fixture)
			continue
		}
		if w.Bytes != c.bytes || w.Source != c.source || w.Approximate() != c.approx {
			t.Errorf("%s: DataWritten = (%d, source %d, approx %v), want (%d, source %d, approx %v)",
				c.fixture, w.Bytes, w.Source, w.Approximate(), c.bytes, c.source, c.approx)
		}
	}
}

// TestErrorCounts checks that absent counters stay nil rather than reading as zero.
func TestErrorCounts(t *testing.T) {
	want := func(t *testing.T, label string, got *int64, v int64) {
		t.Helper()
		if got == nil {
			t.Errorf("%s: counter absent, want %d", label, v)
		} else if *got != v {
			t.Errorf("%s = %d, want %d", label, *got, v)
		}
	}
	absent := func(t *testing.T, label string, got *int64) {
		t.Helper()
		if got != nil {
			t.Errorf("%s = %d, want absent", label, *got)
		}
	}

	ata := parseFixture(t, "smart-sda.json").ErrorCounts()
	want(t, "sda Reallocated", ata.Reallocated, 0)
	want(t, "sda Pending", ata.Pending, 0)
	want(t, "sda CRCErrors", ata.CRCErrors, 0)
	want(t, "sda ErrorLogEntries", ata.ErrorLogEntries, 0)
	absent(t, "sda MediaErrors", ata.MediaErrors)
	absent(t, "sda UnsafeShutdowns", ata.UnsafeShutdowns)

	// The Samsung reports neither a pending-sector attribute nor the pending defects log.
	ssd := parseFixture(t, "smart-sdb.json").ErrorCounts()
	want(t, "sdb Reallocated", ssd.Reallocated, 0)
	absent(t, "sdb Pending", ssd.Pending)
	absent(t, "sdb Uncorrectable", ssd.Uncorrectable)

	nvme := parseFixture(t, "smart-nvme.json").ErrorCounts()
	want(t, "nvme MediaErrors", nvme.MediaErrors, 0)
	want(t, "nvme UnsafeShutdowns", nvme.UnsafeShutdowns, 6)
	want(t, "nvme ErrorLogEntries", nvme.ErrorLogEntries, 0)
	absent(t, "nvme Reallocated", nvme.Reallocated)
	absent(t, "nvme CRCErrors", nvme.CRCErrors)

	// The hand-crafted error fixture populates the ATA error log table.
	errs := parseFixture(t, "smart-sda-errors.json").ErrorCounts()
	if errs.ErrorLogEntries == nil || *errs.ErrorLogEntries == 0 {
		t.Error("smart-sda-errors.json: expected a nonzero ATA error-log count")
	}
}

// TestMetricsOnSparseReport checks a report with only the always-present sections reports every
// metric absent.
func TestMetricsOnSparseReport(t *testing.T) {
	r := &Report{Device: Device{Name: "/dev/sdz", Protocol: "ATA"}}
	if _, ok := r.PowerOnHours(); ok {
		t.Error("PowerOnHours should be absent")
	}
	if _, ok := r.PowerCycles(); ok {
		t.Error("PowerCycles should be absent")
	}
	if _, _, ok := r.LifeUsedPercent(); ok {
		t.Error("LifeUsedPercent should be absent")
	}
	if _, _, _, ok := r.SparePercent(); ok {
		t.Error("SparePercent should be absent")
	}
	if _, _, ok := r.TempRange(); ok {
		t.Error("TempRange should be absent")
	}
	if _, ok := r.DataWritten(); ok {
		t.Error("DataWritten should be absent")
	}
	if e := r.ErrorCounts(); e.Reallocated != nil || e.MediaErrors != nil {
		t.Error("ErrorCounts should be entirely absent")
	}
}

// TestCapacityBytes pins the user_capacity -> nvme_total_capacity fallback.
func TestCapacityBytes(t *testing.T) {
	for _, c := range []struct {
		fixture string
		want    int64
		ok      bool
	}{
		{"smart-sda.json", 22000969973760, true},
		{"smart-sdb.json", 500107862016, true},
		{"smart-nvme.json", 2000398934016, true},
		// The sparse Apple NVMe reports neither field: absent, not zero.
		{"smart-apple-nvme.json", 0, false},
	} {
		r := parseFixture(t, c.fixture)
		got, ok := r.CapacityBytes()
		if ok != c.ok || got != c.want {
			t.Errorf("%s: CapacityBytes = (%d,%v), want (%d,%v)", c.fixture, got, ok, c.want, c.ok)
		}
	}
	if got, ok := (&Report{}).CapacityBytes(); ok || got != 0 {
		t.Errorf("empty report: CapacityBytes = (%d,%v), want (0,false)", got, ok)
	}
	// No fixture reaches the NVMe fallback: every captured NVMe drive reports user_capacity.
	total := int64(494384795648)
	if got, ok := (&Report{NVMeTotalCapacity: new(total)}).CapacityBytes(); !ok || got != total {
		t.Errorf("nvme_total_capacity fallback = (%d,%v), want (%d,true)", got, ok, total)
	}
}

// TestSectorBytes pins the 512-byte default the "Logical Sectors *" counters are scaled by.
func TestSectorBytes(t *testing.T) {
	for _, f := range []string{"smart-sda.json", "smart-sdb.json", "smart-nvme.json"} {
		if got := parseFixture(t, f).SectorBytes(); got != 512 {
			t.Errorf("%s: SectorBytes = %d, want 512", f, got)
		}
	}
	if got := (&Report{}).SectorBytes(); got != 512 {
		t.Errorf("unreported block size: SectorBytes = %d, want the 512 default", got)
	}
	if got := (&Report{LogicalBlockSize: new(4096)}).SectorBytes(); got != 4096 {
		t.Errorf("4Kn drive: SectorBytes = %d, want 4096", got)
	}
}

// TestDataBytesReadsTheUnitFromTheName uses the names smartctl's drive database gives 241/242.
func TestDataBytesReadsTheUnitFromTheName(t *testing.T) {
	for _, c := range []struct {
		name, raw string
		want      int64
		ok        bool
	}{
		{"Total_LBAs_Written", "10", 10 * 512, true},
		{"Total_Host_LBA_Read", "10", 10 * 512, true},
		{"Host_Writes_32MiB", "10", 10 * 32 << 20, true},
		{"Lifetime_Writes_GiB", "10", 10 << 30, true},
		{"Lifetime_Wts_Frm_Hst_GB", "10", 10e9, true},
		{"Host_Writes", "10", 0, false},
		{"Total_LBAs_Written_Low", "0x0000000010", 0, false},
		{"Host_Writes_32MiB", "281474976710655", 0, false}, // would overflow
	} {
		a := ATAAttribute{ID: 241, Name: c.name, Raw: ATARaw{String: c.raw}}
		if got, ok := a.DataBytes(); got != c.want || ok != c.ok {
			t.Errorf("%s raw %s: DataBytes = %d, %v; want %d, %v", c.name, c.raw, got, ok, c.want, c.ok)
		}
	}
}
