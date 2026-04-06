package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runRoot executes newRoot() with args, captures stdout/stderr, returns the
// exit error from cobra (nil on success).
func runRoot(t *testing.T, dir string, args ...string) (string, string, error) {
	t.Helper()
	cmd := newRoot()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	full := append([]string{"-C", dir}, args...)
	cmd.SetArgs(full)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

// gitInit creates a temp repo with one commit on `main`.
func gitInit(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitRun(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=t@e.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=t@e.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func TestRunInNonRepo(t *testing.T) {
	dir := t.TempDir()
	_, _, err := runRoot(t, dir)
	if err == nil {
		t.Fatal("expected error in non-repo")
	}
	if !strings.Contains(err.Error(), "not inside a git repository") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRunSingleBranchSaysNothingToAudit(t *testing.T) {
	dir := gitInit(t)
	stdout, _, err := runRoot(t, dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout, "Only one branch") {
		t.Errorf("missing nothing-to-audit message: %q", stdout)
	}
}

func TestRunSingleBranchQuiet(t *testing.T) {
	dir := gitInit(t)
	stdout, _, err := runRoot(t, dir, "--quiet")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stdout != "" {
		t.Errorf("--quiet should suppress output, got %q", stdout)
	}
}

func TestRunSingleBranchJSONStillEmitsArray(t *testing.T) {
	dir := gitInit(t)
	stdout, _, err := runRoot(t, dir, "--json")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	trim := strings.TrimSpace(stdout)
	if !strings.HasPrefix(trim, "[") || !strings.HasSuffix(trim, "]") {
		t.Errorf("single-branch JSON should still be a valid array, got %q", stdout)
	}
}

func TestRunSingleBranchCleanEmitsCommentOnly(t *testing.T) {
	dir := gitInit(t)
	stdout, _, err := runRoot(t, dir, "--clean")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout, "Nothing to clean") {
		t.Errorf("single-branch clean output should be `# Nothing to clean.`, got %q", stdout)
	}
}

func TestRunTableOutput(t *testing.T) {
	dir := gitInit(t)
	gitRun(t, dir, "checkout", "-q", "-b", "feat/x")
	if err := os.WriteFile(filepath.Join(dir, "x.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "feat work")
	gitRun(t, dir, "checkout", "-q", "main")

	stdout, _, err := runRoot(t, dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"BRANCH", "STATUS", "feat/x", "main"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("missing %q in:\n%s", want, stdout)
		}
	}
}

func TestRunJSONOutput(t *testing.T) {
	dir := gitInit(t)
	gitRun(t, dir, "checkout", "-q", "-b", "feat/y")
	if err := os.WriteFile(filepath.Join(dir, "y.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "y")
	gitRun(t, dir, "checkout", "-q", "main")

	stdout, _, err := runRoot(t, dir, "--json")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(stdout), "[") {
		t.Errorf("expected JSON array, got %q", stdout)
	}
	if !strings.Contains(stdout, `"name":`) {
		t.Errorf("expected JSON branch entries, got %q", stdout)
	}
}

func TestRunCleanOutput(t *testing.T) {
	dir := gitInit(t)
	gitRun(t, dir, "checkout", "-q", "-b", "done")
	if err := os.WriteFile(filepath.Join(dir, "d.txt"), []byte("d"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "done")
	gitRun(t, dir, "checkout", "-q", "main")
	gitRun(t, dir, "merge", "-q", "--no-ff", "-m", "merge done", "done")

	stdout, _, err := runRoot(t, dir, "--clean")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout, "git branch -d done") {
		t.Errorf("expected delete command, got %q", stdout)
	}
}

func TestRunNegativeDaysIsRejected(t *testing.T) {
	dir := gitInit(t)
	_, _, err := runRoot(t, dir, "--days", "-1")
	if err == nil {
		t.Fatal("expected error for --days -1")
	}
	if !strings.Contains(err.Error(), "--days") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRunMutuallyExclusiveQuietVerbose(t *testing.T) {
	dir := gitInit(t)
	_, _, err := runRoot(t, dir, "--quiet", "--verbose")
	if err == nil {
		t.Fatal("expected error for --quiet --verbose")
	}
}

func TestRunMutuallyExclusiveJSONClean(t *testing.T) {
	dir := gitInit(t)
	_, _, err := runRoot(t, dir, "--json", "--clean")
	if err == nil {
		t.Fatal("expected error for --json --clean")
	}
}

func TestRunVersionFlag(t *testing.T) {
	dir := t.TempDir()
	stdout, _, err := runRoot(t, dir, "--version")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout, "cuscus version") {
		t.Errorf("expected version output, got %q", stdout)
	}
}

func TestRunHelpFlag(t *testing.T) {
	dir := t.TempDir()
	stdout, _, err := runRoot(t, dir, "--help")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Usage:", "Flags:", "--days", "--clean", "--json"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("missing %q in help output", want)
		}
	}
}

func TestRunVerboseEmitsDetectedBase(t *testing.T) {
	dir := gitInit(t)
	gitRun(t, dir, "checkout", "-q", "-b", "feat/v")
	if err := os.WriteFile(filepath.Join(dir, "v.txt"), []byte("v"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-q", "-m", "v")
	gitRun(t, dir, "checkout", "-q", "main")

	_, stderr, err := runRoot(t, dir, "--verbose")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stderr, "detected base branch = main") {
		t.Errorf("expected verbose base detection, got %q", stderr)
	}
	if !strings.Contains(stderr, "scanned") {
		t.Errorf("expected scan summary in verbose output, got %q", stderr)
	}
}

func TestNoColorEnabledHonorsEnv(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if !noColorEnabled(&bytes.Buffer{}) {
		t.Error("NO_COLOR=1 should disable color")
	}
}

func TestNoColorEnabledNonFile(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	// Buffers (not *os.File) get color enabled by default in this code path.
	if noColorEnabled(&bytes.Buffer{}) {
		t.Error("non-file writer should not force NoColor when NO_COLOR is unset")
	}
}
