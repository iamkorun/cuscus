// Command cuscus audits local git branches.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/iamkorun/cuscus/internal/audit"
	"github.com/iamkorun/cuscus/internal/git"
	"github.com/iamkorun/cuscus/internal/output"
	"github.com/spf13/cobra"
)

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
		os.Exit(1)
	}
}

func newRoot() *cobra.Command {
	f := &flags{}
	cmd := &cobra.Command{
		Use:           "cuscus",
		Short:         "Audit your git branches — spot stale, merged, and convention-breaking branches fast",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: false,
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
	return cmd
}

func run(f *flags, stdout, stderr interface {
	Write(p []byte) (int, error)
}) error {
	r := git.ExecRunner{Dir: f.path}
	if err := git.IsRepo(r); err != nil {
		fmt.Fprintln(stderr, "cuscus: not inside a git repository")
		return err
	}

	base := f.base
	if base == "" {
		detected, err := git.DetectBase(r)
		if err != nil {
			fmt.Fprintln(stderr, "cuscus:", err)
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
	if len(branches) <= 1 {
		if !f.quiet {
			fmt.Fprintln(stdout, "Only one branch — nothing to audit.")
		}
		return nil
	}

	reports := audit.Audit(branches, f.days, time.Now())

	opt := output.Options{
		NoColor: noColorEnabled(),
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

func noColorEnabled() bool {
	if os.Getenv("NO_COLOR") != "" {
		return true
	}
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) == 0
}
