package audit

import (
	"testing"
	"time"

	"github.com/iamkorun/cuscus/internal/git"
)

func TestHumanAge(t *testing.T) {
	cases := []struct {
		name string
		d    time.Duration
		want string
	}{
		{"sub-minute", 10 * time.Second, "just now"},
		{"minute boundary", 59*time.Second + 999*time.Millisecond, "just now"},
		{"exactly one minute", 1 * time.Minute, "1m ago"},
		{"five minutes", 5 * time.Minute, "5m ago"},
		{"hour boundary", 59 * time.Minute, "59m ago"},
		{"exactly one hour", 1 * time.Hour, "1h ago"},
		{"two hours", 2 * time.Hour, "2h ago"},
		{"day boundary", 23 * time.Hour, "23h ago"},
		{"three days", 72 * time.Hour, "3d ago"},
		{"month boundary", 29 * 24 * time.Hour, "29d ago"},
		{"two months", 60 * 24 * time.Hour, "2mo ago"},
		{"year boundary", 364 * 24 * time.Hour, "12mo ago"},
		{"one year", 400 * 24 * time.Hour, "1y ago"},
		{"negative duration (clock skew)", -5 * time.Minute, "just now"},
		{"zero", 0, "just now"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := HumanAge(c.d); got != c.want {
				t.Errorf("HumanAge(%v)=%q want %q", c.d, got, c.want)
			}
		})
	}
}

func TestAuditEmpty(t *testing.T) {
	if got := Audit(nil, 14, time.Now()); len(got) != 0 {
		t.Errorf("Audit(nil) returned %d reports, want 0", len(got))
	}
}

func TestAuditCurrentBeatsEverythingElse(t *testing.T) {
	now := time.Now()
	branches := []git.Branch{
		// Current AND merged AND ancient — CURRENT must win.
		{Name: "main", IsCurrent: true, Merged: true, LastCommit: now.Add(-365 * 24 * time.Hour)},
	}
	if got := Audit(branches, 14, now); got[0].Status != StatusCurrent {
		t.Errorf("current branch should always be CURRENT, got %s", got[0].Status)
	}
}

func TestAuditZeroDaysThresholdMakesEverythingStale(t *testing.T) {
	now := time.Now()
	branches := []git.Branch{
		{Name: "feat", LastCommit: now.Add(-1 * time.Hour)},
	}
	got := Audit(branches, 0, now)
	if got[0].Status != StatusStale {
		t.Errorf("with --days 0, any non-current branch should be STALE, got %s", got[0].Status)
	}
}

func TestAuditStatuses(t *testing.T) {
	now := time.Date(2026, 4, 6, 12, 0, 0, 0, time.UTC)
	branches := []git.Branch{
		{Name: "main", IsCurrent: true, LastCommit: now.Add(-1 * time.Hour)},
		{Name: "feat/new", LastCommit: now.Add(-2 * 24 * time.Hour)},
		{Name: "old/stale", LastCommit: now.Add(-30 * 24 * time.Hour)},
		{Name: "done/merged", LastCommit: now.Add(-5 * 24 * time.Hour), Merged: true},
	}
	got := Audit(branches, 14, now)
	if len(got) != 4 {
		t.Fatalf("len=%d want 4", len(got))
	}
	want := []Status{StatusCurrent, StatusFresh, StatusStale, StatusMerged}
	for i, w := range want {
		if got[i].Status != w {
			t.Errorf("branch %s: status=%s want %s", got[i].Branch.Name, got[i].Status, w)
		}
	}
}

func TestAuditMergedBeatsStale(t *testing.T) {
	now := time.Now()
	b := []git.Branch{{Name: "x", LastCommit: now.Add(-90 * 24 * time.Hour), Merged: true}}
	r := Audit(b, 14, now)
	if r[0].Status != StatusMerged {
		t.Errorf("merged should beat stale, got %s", r[0].Status)
	}
}
