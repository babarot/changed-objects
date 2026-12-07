// Package gittest builds throwaway git repositories for tests, with the git
// command line, so that tests see what a real clone looks like: a remote, its
// remote-tracking branches, local branches and a detached HEAD.
package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Repo is a clone of a bare repository named origin, both in a temporary
// directory. Dir is the clone's work tree.
type Repo struct {
	t      testing.TB
	Dir    string
	Origin string
}

// New makes a bare repository and a clone of it with main as its branch. The
// clone has no commits yet.
func New(t testing.TB) *Repo {
	t.Helper()
	root := t.TempDir()
	r := &Repo{t: t, Dir: filepath.Join(root, "work"), Origin: filepath.Join(root, "origin.git")}
	run(t, root, "init", "--quiet", "--bare", "--initial-branch=main", r.Origin)
	run(t, root, "clone", "--quiet", r.Origin, r.Dir)
	r.Git("config", "user.name", "gittest")
	r.Git("config", "user.email", "gittest@example.com")
	r.Git("config", "commit.gpgsign", "false")
	r.Git("checkout", "--quiet", "-B", "main")
	return r
}

// Git runs git in the work tree and returns its output, trimmed. It fails the
// test when git fails.
func (r *Repo) Git(args ...string) string {
	r.t.Helper()
	return run(r.t, r.Dir, args...)
}

// Write writes files in the work tree, by path relative to it, making their
// directories.
func (r *Repo) Write(files map[string]string) {
	r.t.Helper()
	for name, content := range files {
		p := filepath.Join(r.Dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
}

// Remove deletes files from the work tree, by path relative to it.
func (r *Repo) Remove(names ...string) {
	r.t.Helper()
	for _, name := range names {
		if err := os.Remove(filepath.Join(r.Dir, filepath.FromSlash(name))); err != nil {
			r.t.Fatal(err)
		}
	}
}

// Commit stages every change in the work tree and commits it, returning the
// new commit's hash.
func (r *Repo) Commit(msg string) string {
	r.t.Helper()
	r.Git("add", "--all")
	r.Git("commit", "--quiet", "--allow-empty", "-m", msg)
	return r.Git("rev-parse", "HEAD")
}

// Push pushes the current branch to origin, which also moves its
// remote-tracking branch.
func (r *Repo) Push() {
	r.t.Helper()
	r.Git("push", "--quiet", "origin", "HEAD")
}

// Run runs git in dir with the same settings as Repo.Git, for what a Repo
// does not cover, such as making a shallow clone of Origin.
func Run(t testing.TB, dir string, args ...string) string {
	t.Helper()
	return run(t, dir, args...)
}

func run(t testing.TB, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	// The user's and the system's git settings (signing, hooks, default
	// branch) must not change what the tests see
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
