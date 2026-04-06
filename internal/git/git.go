// Package git wraps the `git` binary to gather branch info.
package git

import (
	"fmt"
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
	cmd.Env = append(cmd.Env, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "PATH="+pathEnv())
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
func ListBranches(r Runner, base string) ([]Branch, error) {
	// name<TAB>unix-timestamp<TAB>*/space (current marker)
	const sep = "\x1f"
	format := "%(refname:short)" + sep + "%(committerdate:unix)" + sep + "%(HEAD)"
	out, err := r.Run("for-each-ref", "--format="+format, "refs/heads/")
	if err != nil {
		return nil, err
	}
	var branches []Branch
	for _, raw := range splitLines(out) {
		parts := strings.Split(raw, sep)
		if len(parts) < 3 {
			continue
		}
		ts, _ := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		b := Branch{
			Name:       parts[0],
			LastCommit: time.Unix(ts, 0),
			IsCurrent:  strings.TrimSpace(parts[2]) == "*",
		}
		if b.Name != base {
			a, be, err := aheadBehind(r, base, b.Name)
			if err == nil {
				b.Ahead, b.Behind = a, be
			}
			b.Merged = isMerged(r, base, b.Name)
		}
		branches = append(branches, b)
	}
	return branches, nil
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
	behind, _ := strconv.Atoi(fields[0])
	ahead, _ := strconv.Atoi(fields[1])
	return ahead, behind, nil
}

func isMerged(r Runner, base, branch string) bool {
	out, err := r.Run("branch", "--merged", base, "--format=%(refname:short)")
	if err != nil {
		return false
	}
	for _, name := range splitLines(out) {
		if strings.TrimSpace(name) == branch {
			return true
		}
	}
	return false
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func pathEnv() string {
	if p, err := exec.LookPath("git"); err == nil {
		_ = p
	}
	// Pass through current PATH.
	return getenv("PATH")
}
