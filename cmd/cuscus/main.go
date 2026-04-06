// Command cuscus audits local git branches.
package main

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/iamkorun/cuscus/internal/audit"
	"github.com/iamkorun/cuscus/internal/git"
	"github.com/iamkorun/cuscus/internal/output"
	"github.com/spf13/cobra"
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "0.1.0"

type flags struct {
	days    int
	base    string
	clean   bool
	jsonOut bool
	verbose bool
	quiet   bool
	path    string
}

func main() {
	if err := newRoot().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "cuscus:", err)
		os.Exit(1)
	}
}

func newRoot() *cobra.Command {
	f := &flags{}
	cmd := &cobra.Command{
		Use:   "cuscus",
		Short: "Audit your git branches — spot stale, merged, and forgotten branches fast",
		Long: `cuscus audits every local git branch and prints a single table showing
age, ahead/behind counts vs the base branch, and health status (FRESH /
STALE / MERGED / CURRENT). Pipe the --clean output to delete merged and
stale branches in bulk, or use --json for scripting.`,
		Example: `  cuscus                       # default table
  cuscus --days 30             # mark stale only after 30 days
  cuscus --base develop        # use a non-main base branch
  cuscus --clean               # print delete commands (review then pipe)
  cuscus --json | jq '.[]'     # machine-readable output
  cuscus -C ~/code/other-repo  # audit a different repo`,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(f, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().IntVarP(&f.days, "days", "d", 14, "stale threshold in days")
	cmd.Flags().StringVarP(&f.base, "base", "b", "", "base branch (auto-detects main/master)")
	cmd.Flags().BoolVar(&f.clean, "clean", false, "print git branch delete commands for merged+stale branches")
	cmd.Flags().BoolVar(&f.jsonOut, "json", false, "machine-readable JSON output")
	cmd.Flags().BoolVarP(&f.verbose, "verbose", "v", false, "verbose output")
	cmd.Flags().BoolVarP(&f.quiet, "quiet", "q", false, "suppress non-essential output")
	cmd.Flags().StringVarP(&f.path, "dir", "C", "", "run in the given directory")

	cmd.SetVersionTemplate("cuscus version {{.Version}}\n")
	return cmd
}

func run(f *flags, stdout, stderr io.Writer) error {
	if f.days < 0 {
		return fmt.Errorf("--days must be >= 0, got %d", f.days)
	}
	if f.quiet && f.verbose {
		return fmt.Errorf("--quiet and --verbose are mutually exclusive")
	}
	if f.clean && f.jsonOut {
		return fmt.Errorf("--clean and --json are mutually exclusive")
	}

	r := git.ExecRunner{Dir: f.path}
	if err := git.IsRepo(r); err != nil {
		return fmt.Errorf("not inside a git repository")
	}

	base := f.base
	if base == "" {
		detected, err := git.DetectBase(r)
		if err != nil {
			return err
		}
		base = detected
		if f.verbose {
			fmt.Fprintf(stderr, "cuscus: detected base branch = %s\n", base)
		}
	}

	branches, err := git.ListBranches(r, base)
	if err != nil {
		return err
	}

	if f.verbose {
		fmt.Fprintf(stderr, "cuscus: scanned %d branches (stale threshold = %dd)\n", len(branches), f.days)
	}

	// Friendly short-circuit for the default table view: a fresh repo with
	// only the base branch is not interesting. JSON and --clean callers are
	// scripts; they get a real (possibly single-element) result instead.
	if len(branches) <= 1 && !f.jsonOut && !f.clean {
		if !f.quiet {
			fmt.Fprintln(stdout, "Only one branch — nothing to audit.")
		}
		return nil
	}

	reports := audit.Audit(branches, f.days, time.Now())

	opt := output.Options{
		NoColor: noColorEnabled(stdout),
		Quiet:   f.quiet,
	}

	switch {
	case f.jsonOut:
		return output.JSON(stdout, reports)
	case f.clean:
		return output.Clean(stdout, reports)
	default:
		return output.Table(stdout, reports, opt)
	}
}

// noColorEnabled returns true when ANSI color should be suppressed.
// It honors the NO_COLOR convention (https://no-color.org) and disables
// color when the writer is not a terminal (e.g. when piped to a file).
func noColorEnabled(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return true
	}
	// Only os.Stdout exposes a TTY check; if the caller passes a buffer
	// (tests), assume color is fine — tests use Options directly anyway.
	if f, ok := w.(*os.File); ok {
		fi, err := f.Stat()
		if err != nil {
			return true
		}
		return (fi.Mode() & os.ModeCharDevice) == 0
	}
	return false
}
