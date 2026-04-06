package audit

import (
	"testing"
	"time"

	"github.com/iamkorun/cuscus/internal/git"
)

func TestHumanAge(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{10 * time.Second, "just now"},
		{5 * time.Minute, "5m ago"},
		{2 * time.Hour, "2h ago"},
		{72 * time.Hour, "3d ago"},
		{60 * 24 * time.Hour, "2mo ago"},
		{400 * 24 * time.Hour, "1y ago"},
	}
	for _, c := range cases {
		if got := HumanAge(c.d); got != c.want {
			t.Errorf("HumanAge(%v)=%q want %q", c.d, got, c.want)
		}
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
