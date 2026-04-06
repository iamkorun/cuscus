package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=t@e.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=t@e.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "main")
	// First commit.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func TestIsRepo(t *testing.T) {
	dir := newRepo(t)
	r := ExecRunner{Dir: dir}
	if err := IsRepo(r); err != nil {
		t.Errorf("IsRepo on real repo: %v", err)
	}
	r2 := ExecRunner{Dir: t.TempDir()}
	if err := IsRepo(r2); err == nil {
		t.Errorf("IsRepo on non-repo should fail")
	}
}

func TestDetectBase(t *testing.T) {
	dir := newRepo(t)
	r := ExecRunner{Dir: dir}
	base, err := DetectBase(r)
	if err != nil {
		t.Fatal(err)
	}
	if base != "main" {
		t.Errorf("base=%q want main", base)
	}
}

func TestListBranchesAheadBehindMerged(t *testing.T) {
	dir := newRepo(t)
	// Create feat branch with a new commit (ahead).
	gitCmd(t, dir, "checkout", "-q", "-b", "feat")
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-q", "-m", "feat work")

	// Create a branch then merge it into main.
	gitCmd(t, dir, "checkout", "-q", "main")
	gitCmd(t, dir, "checkout", "-q", "-b", "done")
	if err := os.WriteFile(filepath.Join(dir, "c.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-q", "-m", "done work")
	gitCmd(t, dir, "checkout", "-q", "main")
	gitCmd(t, dir, "merge", "-q", "--no-ff", "-m", "merge done", "done")

	r := ExecRunner{Dir: dir}
	branches, err := ListBranches(r, "main")
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Branch{}
	for _, b := range branches {
		byName[b.Name] = b
	}
	if b, ok := byName["feat"]; !ok || b.Ahead != 1 {
		t.Errorf("feat ahead=%d want 1 (ok=%v)", b.Ahead, ok)
	}
	if b := byName["done"]; !b.Merged {
		t.Errorf("done should be merged: %+v", b)
	}
	if b := byName["main"]; !b.IsCurrent {
		t.Errorf("main should be current: %+v", b)
	}
}

func TestNotARepo(t *testing.T) {
	r := ExecRunner{Dir: t.TempDir()}
	if err := IsRepo(r); err == nil {
		t.Error("expected error for non-repo")
	}
}

func TestDetectBaseFallsBackToMaster(t *testing.T) {
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "master")
	if err := os.WriteFile(filepath.Join(dir, "x"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-q", "-m", "init")

	r := ExecRunner{Dir: dir}
	base, err := DetectBase(r)
	if err != nil {
		t.Fatal(err)
	}
	if base != "master" {
		t.Errorf("base=%q want master", base)
	}
}

func TestDetectBaseUnknown(t *testing.T) {
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "trunk")
	if err := os.WriteFile(filepath.Join(dir, "x"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-q", "-m", "init")

	r := ExecRunner{Dir: dir}
	if _, err := DetectBase(r); err == nil {
		t.Error("expected error when no main/master/origin HEAD exists")
	}
}

func TestListBranchesNoMergedYet(t *testing.T) {
	dir := newRepo(t)
	// One extra branch, never merged.
	gitCmd(t, dir, "checkout", "-q", "-b", "lone")
	if err := os.WriteFile(filepath.Join(dir, "lone.txt"), []byte("z"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-q", "-m", "lone")
	gitCmd(t, dir, "checkout", "-q", "main")

	r := ExecRunner{Dir: dir}
	branches, err := ListBranches(r, "main")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range branches {
		if b.Name == "lone" && b.Merged {
			t.Errorf("lone should not be merged: %+v", b)
		}
	}
}

func TestSplitLinesEdgeCases(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"\n", 0},
		{"a", 1},
		{"a\n", 1},
		{"a\nb", 2},
		{"a\r\nb\r\n", 2},
	}
	for _, c := range cases {
		got := splitLines(c.in)
		if len(got) != c.want {
			t.Errorf("splitLines(%q) len=%d want %d", c.in, len(got), c.want)
		}
	}
}

func TestAheadBehindBadBranch(t *testing.T) {
	dir := newRepo(t)
	r := ExecRunner{Dir: dir}
	if _, _, err := aheadBehind(r, "main", "does-not-exist"); err == nil {
		t.Error("expected error for missing branch")
	}
}
