package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/iamkorun/cuscus/internal/audit"
	"github.com/iamkorun/cuscus/internal/git"
)

func sampleReports() []audit.Report {
	now := time.Now()
	return audit.Audit([]git.Branch{
		{Name: "main", IsCurrent: true, LastCommit: now.Add(-1 * time.Hour)},
		{Name: "feat/a", LastCommit: now.Add(-2 * 24 * time.Hour), Ahead: 3, Behind: 1},
		{Name: "feat/old", LastCommit: now.Add(-40 * 24 * time.Hour)},
		{Name: "done", LastCommit: now.Add(-5 * 24 * time.Hour), Merged: true},
	}, 14, now)
}

func TestTableNoColor(t *testing.T) {
	var buf bytes.Buffer
	if err := Table(&buf, sampleReports(), Options{NoColor: true}); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	for _, want := range []string{"BRANCH", "feat/a", "FRESH", "STALE", "MERGED"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "\x1b[") {
		t.Errorf("no-color output still has ANSI: %q", s)
	}
}

func TestTableColor(t *testing.T) {
	var buf bytes.Buffer
	_ = Table(&buf, sampleReports(), Options{NoColor: false})
	if !strings.Contains(buf.String(), "\x1b[") {
		t.Errorf("expected ANSI escapes in colored output")
	}
}

func TestJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := JSON(&buf, sampleReports()); err != nil {
		t.Fatal(err)
	}
	var got []audit.Report
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("bad json: %v", err)
	}
	if len(got) != 4 {
		t.Errorf("len=%d want 4", len(got))
	}
}

func TestClean(t *testing.T) {
	var buf bytes.Buffer
	_ = Clean(&buf, sampleReports())
	s := buf.String()
	if !strings.Contains(s, "git branch -d done") {
		t.Errorf("missing delete for merged: %s", s)
	}
	if !strings.Contains(s, "git branch -D feat/old") {
		t.Errorf("missing force-delete for stale: %s", s)
	}
	if strings.Contains(s, "main") {
		t.Errorf("should not try to delete current branch: %s", s)
	}
}

func TestCleanEmpty(t *testing.T) {
	var buf bytes.Buffer
	_ = Clean(&buf, nil)
	if !strings.Contains(buf.String(), "Nothing to clean") {
		t.Errorf("expected nothing-to-clean message")
	}
}
