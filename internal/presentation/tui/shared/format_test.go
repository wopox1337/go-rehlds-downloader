package shared

import (
	"strings"
	"testing"
	"time"

	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		input int64
		want  string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.0 KB"},
		{3 * 1024, "3.0 KB"},
		{1024 * 1024, "1.0 MB"},
		{int64(5.5 * 1024 * 1024), "5.5 MB"},
		{2470486195, "2.3 GB"},
	}
	for _, c := range cases {
		if got := FormatBytes(c.input); got != c.want {
			t.Errorf("FormatBytes(%d) = %q, want %q", c.input, got, c.want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		input time.Duration
		want  string
	}{
		{0, "0.00s"},
		{500 * time.Millisecond, "0.50s"},
		{2 * time.Second, "2.0s"},
		{90 * time.Second, "90.0s"},
		{time.Hour + 2*time.Minute, "3720.0s"},
	}
	for _, c := range cases {
		if got := FormatDuration(c.input); got != c.want {
			t.Errorf("FormatDuration(%v) = %q, want %q", c.input, got, c.want)
		}
	}
}

func TestPercentOf(t *testing.T) {
	if got := PercentOf(0, 100); got != 0 {
		t.Errorf("PercentOf(0,100) = %v, want 0", got)
	}
	if got := PercentOf(50, 100); got != 0.5 {
		t.Errorf("PercentOf(50,100) = %v, want 0.5", got)
	}
	if got := PercentOf(100, 100); got != 1 {
		t.Errorf("PercentOf(100,100) = %v, want 1", got)
	}
	if got := PercentOf(0, 0); got != 0 {
		t.Errorf("PercentOf(0,0) = %v, want 0 (avoid division by zero)", got)
	}
	if got := PercentOf(120, 100); got != 1.2 {
		t.Errorf("PercentOf(120,100) = %v, want 1.2", got)
	}
}

func TestComponentIDs(t *testing.T) {
	components := []entity.Component{
		{ID: "rehlds"},
		{ID: "reunion"},
		{ID: "rechecker"},
	}
	want := []string{"rehlds", "reunion", "rechecker"}
	got := ComponentIDs(components)
	if len(got) != len(want) {
		t.Fatalf("ComponentIDs len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ComponentIDs[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestComponentTableHeaders(t *testing.T) {
	out := ComponentTable(68, [][]string{
		{"● ReHLDS", "rehlds"},
		{"○ ReUnion", "reunion"},
	})
	if !strings.Contains(out, "ReHLDS") || !strings.Contains(out, "ReUnion") {
		t.Errorf("ComponentTable output missing rows: %q", out)
	}
	if !strings.Contains(out, "●") {
		t.Errorf("ComponentTable output missing selection marker: %q", out)
	}
}

func TestResultsTableHeaders(t *testing.T) {
	out := ResultsTable([][]string{
		{"✓ OK", "ReHLDS", "3.8.1.0", "./rehlds_output/rehlds.zip"},
	})
	if !strings.Contains(out, "Details") {
		t.Errorf("ResultsTable output missing Details header: %q", out)
	}
	if !strings.Contains(out, "ReHLDS") || !strings.Contains(out, "3.8.1.0") {
		t.Errorf("ResultsTable output missing row data: %q", out)
	}
}

func TestTableWidthConstants(t *testing.T) {
	if StatusColumnWidth(100) < 6 {
		t.Errorf("StatusColumnWidth(100) = %d, want >= 6", StatusColumnWidth(100))
	}
	if got := StatusBarWidth(100); got != 53 {
		t.Errorf("StatusBarWidth(100) = %d, want 53", got)
	}
	if got := ProgressBarWidth(100); got != 100 {
		t.Errorf("ProgressBarWidth(100) = %d, want 100", got)
	}
}

func TestComponentTableStyles(t *testing.T) {
	st := SelectionTableStyles()
	if st.Selected.GetForeground() == st.Header.GetForeground() {
		t.Errorf("SelectionTableStyles selected/header colors should differ")
	}
}

func TestComponentTableWidths(t *testing.T) {
	// The component table is built from fixed Component/Release columns plus a
	// Status column that fills the remaining width.
	out := ComponentTable(100, [][]string{{"● ReHLDS", "rehlds"}})
	if !strings.Contains(out, "Component") || !strings.Contains(out, "● ReHLDS") {
		t.Errorf("ComponentTable(100) rendered unexpected output: %q", out)
	}
}

func TestKeysBindingList(t *testing.T) {
	bindings := Keys.ShortHelp()
	if len(bindings) == 0 {
		t.Fatal("Keys.ShortHelp() is empty")
	}
}
