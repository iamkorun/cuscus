// Package git wraps the `git` binary to gather branch info.
package git

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Runner executes a git subcommand and returns stdout.
type Runner interface {
	Run(args ...string) (string, error)
}

// ExecRunner runs git using os/exec in the given working directory.
type ExecRunner struct {
	Dir string
}

// Run implements Runner.
func (e ExecRunner) Run(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	if e.Dir != "" {
		cmd.Dir = e.Dir
	}
	// Locale-independent output.
	cmd.Env = append(cmd.Env,
		"LC_ALL=C",
		"GIT_TERMINAL_PROMPT=0",
		"PATH="+os.Getenv("PATH"),
	)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

// Branch describes one local branch.
type Branch struct {
	Name       string    `json:"name"`
	LastCommit time.Time `json:"last_commit"`
	Ahead      int       `json:"ahead"`
	Behind     int       `json:"behind"`
	Merged     bool      `json:"merged"`
	IsCurrent  bool      `json:"is_current"`
}

// IsRepo returns nil if the runner points at a git work-tree.
func IsRepo(r Runner) error {
	out, err := r.Run("rev-parse", "--is-inside-work-tree")
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) != "true" {
		return fmt.Errorf("not inside a git work tree")
	}
	return nil
}

// DetectBase returns the base branch: prefers `main`, then `master`, else HEAD of origin.
func DetectBase(r Runner) (string, error) {
	for _, name := range []string{"main", "master"} {
		if _, err := r.Run("show-ref", "--verify", "--quiet", "refs/heads/"+name); err == nil {
			return name, nil
		}
	}
	// Fall back to remote HEAD.
	if out, err := r.Run("symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		s := strings.TrimSpace(out)
		if i := strings.LastIndex(s, "/"); i >= 0 {
			return s[i+1:], nil
		}
	}
	return "", fmt.Errorf("could not detect base branch (no main/master)")
}

// ListBranches returns every local branch with metadata relative to base.
//
// Performance note: this issues 1 call to list refs, 1 call to compute the
// merged set, and 1 call per non-base branch for ahead/behind counts. So a
// repo with N branches needs N+1 git invocations, not 2N+1.
func ListBranches(r Runner, base string) ([]Branch, error) {
	const sep = "\x1f"
	format := "%(refname:short)" + sep + "%(committerdate:unix)" + sep + "%(HEAD)"
	out, err := r.Run("for-each-ref", "--format="+format, "refs/heads/")
	if err != nil {
		return nil, fmt.Errorf("list branches: %w", err)
	}
	// Build the merged set in one git call instead of one per branch.
	merged, mergedErr := mergedSet(r, base)
	// If we cannot determine merged status, fall through with an empty set
	// so the user still sees branch ages and ahead/behind counts.

	var branches []Branch
	for _, raw := range splitLines(out) {
		parts := strings.Split(raw, sep)
		if len(parts) < 3 {
			continue
		}
		ts, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		if err != nil {
			// Skip refs with malformed timestamps rather than crashing.
			continue
		}
		b := Branch{
			Name:       parts[0],
			LastCommit: time.Unix(ts, 0),
			IsCurrent:  strings.TrimSpace(parts[2]) == "*",
		}
		if b.Name != base {
			if a, be, err := aheadBehind(r, base, b.Name); err == nil {
				b.Ahead, b.Behind = a, be
			}
			if mergedErr == nil {
				b.Merged = merged[b.Name]
			}
		}
		branches = append(branches, b)
	}
	return branches, nil
}

// mergedSet returns the set of branches that are fully merged into base.
// One git invocation, used to avoid an O(N) loop of `branch --merged` calls.
func mergedSet(r Runner, base string) (map[string]bool, error) {
	out, err := r.Run("branch", "--merged", base, "--format=%(refname:short)")
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool)
	for _, name := range splitLines(out) {
		if name = strings.TrimSpace(name); name != "" {
			set[name] = true
		}
	}
	return set, nil
}

func aheadBehind(r Runner, base, branch string) (int, int, error) {
	out, err := r.Run("rev-list", "--left-right", "--count", base+"..."+branch)
	if err != nil {
		return 0, 0, err
	}
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) != 2 {
		return 0, 0, fmt.Errorf("unexpected rev-list output: %q", out)
	}
	behind, err := strconv.Atoi(fields[0])
	if err != nil {
		return 0, 0, fmt.Errorf("parse behind count %q: %w", fields[0], err)
	}
	ahead, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0, 0, fmt.Errorf("parse ahead count %q: %w", fields[1], err)
	}
	return ahead, behind, nil
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
