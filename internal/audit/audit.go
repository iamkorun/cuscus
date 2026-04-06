// Package audit turns raw branch data into health reports.
package audit

import (
	"fmt"
	"time"

	"github.com/iamkorun/cuscus/internal/git"
)

// Status describes branch health.
type Status string

const (
	StatusFresh   Status = "FRESH"
	StatusStale   Status = "STALE"
	StatusMerged  Status = "MERGED"
	StatusCurrent Status = "CURRENT"
)

// Report is one audited branch row.
type Report struct {
	Branch   git.Branch `json:"branch"`
	Status   Status     `json:"status"`
	AgeHuman string     `json:"age"`
}

// Audit applies stale-threshold rules to every branch.
// now is injectable for tests.
func Audit(branches []git.Branch, staleDays int, now time.Time) []Report {
	threshold := time.Duration(staleDays) * 24 * time.Hour
	out := make([]Report, 0, len(branches))
	for _, b := range branches {
		r := Report{Branch: b, AgeHuman: HumanAge(now.Sub(b.LastCommit))}
		switch {
		case b.IsCurrent:
			r.Status = StatusCurrent
		case b.Merged:
			r.Status = StatusMerged
		case now.Sub(b.LastCommit) > threshold:
			r.Status = StatusStale
		default:
			r.Status = StatusFresh
		}
		out = append(out, r)
	}
	return out
}

// HumanAge renders a duration like "3d ago", "5h ago", "just now".
// Negative or sub-minute durations collapse to "just now" so future-dated
// commits (clock skew) do not produce nonsense like "-3m ago".
func HumanAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	days := int(d.Hours() / 24)
	switch {
	case days < 30:
		return fmt.Sprintf("%dd ago", days)
	case days < 365:
		return fmt.Sprintf("%dmo ago", days/30)
	}
	return fmt.Sprintf("%dy ago", days/365)
}
