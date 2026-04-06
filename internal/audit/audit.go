// Package audit turns raw branch data into health reports.
package audit

import (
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
func HumanAge(d time.Duration) string {
	if d < time.Minute {
		return "just now"
	}
	if d < time.Hour {
		return plural(int(d.Minutes()), "m")
	}
	if d < 24*time.Hour {
		return plural(int(d.Hours()), "h")
	}
	days := int(d.Hours() / 24)
	if days < 30 {
		return plural(days, "d")
	}
	if days < 365 {
		return plural(days/30, "mo")
	}
	return plural(days/365, "y")
}

func plural(n int, unit string) string {
	return itoa(n) + unit + " ago"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
