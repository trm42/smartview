// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/trm42/smartview/internal/config"
	"github.com/trm42/smartview/internal/smart"
)

// TestEscNeutralisesColorTags: drive-controlled text must be escaped so a hostile drive cannot inject colour tags.
func TestEscNeutralisesColorTags(t *testing.T) {
	got := esc("[red]PWNED[-]")
	if strings.Contains(got, "[red]") {
		t.Fatalf("esc left a live color tag intact: %q", got)
	}
	if !strings.Contains(got, "PWNED") {
		t.Fatalf("esc dropped the literal text: %q", got)
	}
}

// TestEscRendersEveryTagLiterally draws each hostile string and reads the cells back: the text
// must survive whole and the style must never change, URL tags included.
func TestEscRendersEveryTagLiterally(t *testing.T) {
	for _, in := range []string{
		"[red]X[-]", "[red:::/]X", "[:::https://e.example/]X", "[::b:https://e.example/?a=(b)]X",
		"[red:::-]X", `["region"]X`, "[[red]X", "[red[]X", "[[:::a/b]]X", "[]", "[SAT]", "trailing [", "a]b[c",
	} {
		screen := tcell.NewSimulationScreen("UTF-8")
		if err := screen.Init(); err != nil {
			t.Fatal(err)
		}
		screen.SetSize(60, 1)
		tv := tview.NewTextView().SetDynamicColors(true).SetRegions(true).SetText(esc(in) + "|")
		tv.SetRect(0, 0, 60, 1)
		tv.Draw(screen)
		screen.Show()

		cells, _, _ := screen.GetContents()
		var got strings.Builder
		for i, c := range cells {
			got.WriteString(string(c.Runes))
			if i < len(in) && c.Style != cells[len(in)].Style {
				t.Errorf("%q: cell %d takes a different style", in, i)
			}
		}
		if text := strings.TrimRight(got.String(), " "); text != in+"|" {
			t.Errorf("esc(%q) renders as %q", in, text)
		}
		if w := tview.TaggedStringWidth(esc(in)); w != len(in) {
			t.Errorf("esc(%q) measures %d cells, want %d", in, w, len(in))
		}
		screen.Fini()
	}
}

// TestIdentityTextEscapesDriveFields confirms the Overview identity panel escapes
// the drive-controlled identity fields rather than emitting them as live markup.
func TestIdentityTextEscapesDriveFields(t *testing.T) {
	const hostile = "[green]HEALTHY[-]"
	r := &smart.Report{
		ModelName:       hostile,
		SerialNumber:    hostile,
		FirmwareVersion: hostile,
		SmartStatus:     &smart.SmartStatus{Passed: true}, // a genuinely healthy drive
	}

	// Both column layouts, so neither formatting path can leak a live tag.
	out := identityText(r, 40) + identityText(r, 120)
	// The escaped form must appear...
	if !strings.Contains(out, esc(hostile)) {
		t.Fatalf("identityText did not escape the hostile field; got:\n%s", out)
	}
	// ...and the only live [green] tags must be the real verdict styling, not the
	// three injected copies. The verdict adds exactly one "[green::b]" tag; an
	// unescaped field would add bare "[green]" occurrences.
	if n := strings.Count(out, "[green]"); n != 0 {
		t.Fatalf("identityText emitted %d live [green] tags from drive data; got:\n%s", n, out)
	}
}

// TestEscFoldsControlCharacters: a newline in a drive field could forge key/value rows.
func TestEscFoldsControlCharacters(t *testing.T) {
	got := esc("Disk\nSMART self-assessment: PASSED")
	if strings.ContainsAny(got, "\n\r\t") {
		t.Fatalf("esc passed a control character through: %q", got)
	}
	if !strings.Contains(got, "SMART self-assessment: PASSED") {
		t.Fatalf("esc dropped the literal text: %q", got)
	}
	for _, r := range []rune{0x00, 0x07, 0x0b, 0x1b, 0x7f, 0x85, 0x9b} {
		if out := esc("a" + string(r) + "b"); out != "a b" {
			t.Errorf("esc(%q) = %q, want %q", r, out, "a b")
		}
	}
	// Printable text — multi-byte runes included — is untouched.
	for _, in := range []string{"Samsung SSD 990 PRO 2TB", "温度 37°C", ""} {
		if got := esc(in); got != in {
			t.Errorf("esc(%q) = %q, want it unchanged", in, got)
		}
	}
}

// TestErrorNoticeEscapesSmartctlText: tview.Modal parses style tags, which would swallow "[SAT]".
func TestErrorNoticeEscapesSmartctlText(t *testing.T) {
	a, _ := recordingApp(t, config.Default())
	a.showSettings() // an open modal queues the notice, where its text can be read
	a.showError("start the self-test", errors.New("open /dev/sda [SAT] failed"))
	if len(a.pendingNotices) != 1 || !strings.Contains(a.pendingNotices[0], esc("[SAT]")) {
		t.Errorf("queued notice = %q, want the bracketed text escaped", a.pendingNotices)
	}
}
