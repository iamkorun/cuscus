// Package output renders audit reports in different formats.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/iamkorun/cuscus/internal/audit"
)

// Options controls rendering.
type Options struct {
	NoColor bool
	Quiet   bool
}

// Table prints a colorized table of the reports.
func Table(w io.Writer, reports []audit.Report, opt Options) error {
	if len(reports) == 0 {
		_, err := fmt.Fprintln(w, "No branches to audit.")
		return err
	}
	headers := []string{"BRANCH", "AGE", "AHEAD", "BEHIND", "STATUS"}
	rows := [][]string{headers}
	for _, r := range reports {
		rows = append(rows, []string{
			r.Branch.Name,
			r.AgeHuman,
			strconv.Itoa(r.Branch.Ahead),
			strconv.Itoa(r.Branch.Behind),
			colorStatus(string(r.Status), r.Status, opt.NoColor),
		})
	}
	widths := colWidths(rows, opt.NoColor)
	for i, row := range rows {
		for j, cell := range row {
			pad := widths[j] - visibleLen(cell, opt.NoColor)
			if pad < 0 {
				pad = 0
			}
			fmt.Fprint(w, cell, strings.Repeat(" ", pad))
			if j < len(row)-1 {
				fmt.Fprint(w, "  ")
			}
		}
		fmt.Fprintln(w)
		if i == 0 {
			for j := range row {
				fmt.Fprint(w, strings.Repeat("-", widths[j]))
				if j < len(row)-1 {
					fmt.Fprint(w, "  ")
				}
			}
			fmt.Fprintln(w)
		}
	}
	return nil
}

// JSON renders reports as JSON.
func JSON(w io.Writer, reports []audit.Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(reports)
}

// Clean prints `git branch -d` commands for merged + stale branches.
func Clean(w io.Writer, reports []audit.Report) error {
	n := 0
	for _, r := range reports {
		if r.Branch.IsCurrent {
			continue
		}
		switch r.Status {
		case audit.StatusMerged:
			fmt.Fprintf(w, "git branch -d %s\n", shellQuote(r.Branch.Name))
			n++
		case audit.StatusStale:
			fmt.Fprintf(w, "git branch -D %s  # STALE — force delete\n", shellQuote(r.Branch.Name))
			n++
		}
	}
	if n == 0 {
		fmt.Fprintln(w, "# Nothing to clean.")
	}
	return nil
}

func shellQuote(s string) string {
	if strings.ContainsAny(s, " \t'\"\\$`") {
		return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
	}
	return s
}

// colors via ANSI escape codes.
const (
	ansiReset  = "\x1b[0m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiRed    = "\x1b[31m"
	ansiCyan   = "\x1b[36m"
)

func colorStatus(text string, s audit.Status, noColor bool) string {
	if noColor {
		return text
	}
	var c string
	switch s {
	case audit.StatusFresh:
		c = ansiGreen
	case audit.StatusStale:
		c = ansiYellow
	case audit.StatusMerged:
		c = ansiRed
	case audit.StatusCurrent:
		c = ansiCyan
	default:
		return text
	}
	return c + text + ansiReset
}

func visibleLen(s string, noColor bool) int {
	if noColor {
		return len(s)
	}
	// Strip ANSI escapes.
	n := 0
	inEsc := false
	for _, r := range s {
		if inEsc {
			if r == 'm' {
				inEsc = false
			}
			continue
		}
		if r == 0x1b {
			inEsc = true
			continue
		}
		n++
	}
	return n
}

func colWidths(rows [][]string, noColor bool) []int {
	w := make([]int, len(rows[0]))
	for _, row := range rows {
		for j, cell := range row {
			if l := visibleLen(cell, noColor); l > w[j] {
				w[j] = l
			}
		}
	}
	return w
}
