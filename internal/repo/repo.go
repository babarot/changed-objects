// Package repo reads what changed between two commits of a Git repository,
// and the trees of those commits, by running the git command line.
//
// Everything here works on commits and their trees, never on the working
// tree, so the result does not depend on what is checked out or on the
// directory the command runs in. Paths are relative to the repository root,
// with "/" as the separator.
package repo

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"time"
)

// Repo is a Git repository, addressed by its root directory.
type Repo struct {
	root string
}

// Open finds the repository that contains dir and returns it with its root
// as the directory every git command runs in.
func Open(dir string) (*Repo, error) {
	out, err := (&Repo{root: dir}).git("rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("not in a git repository: %w", err)
	}
	root := strings.TrimSpace(out)
	if root == "" {
		return nil, fmt.Errorf("%s is not inside a work tree of a git repository", dir)
	}
	return &Repo{root: root}, nil
}

// Root returns the repository's root directory.
func (r *Repo) Root() string { return r.root }

// gitError is a failed git command, with what it wrote to standard error.
type gitError struct {
	args   []string
	stderr string
	err    error
}

func (e *gitError) Error() string {
	msg := strings.TrimSpace(e.stderr)
	if msg == "" {
		msg = e.err.Error()
	}
	return fmt.Sprintf("git %s: %s", strings.Join(e.args, " "), msg)
}

func (e *gitError) Unwrap() error { return e.err }

// exitCode returns the exit code of a failed git command, or -1 when err is
// not one.
func exitCode(err error) int {
	var ge *gitError
	if !errors.As(err, &ge) {
		return -1
	}
	var ee *exec.ExitError
	if !errors.As(ge.err, &ee) {
		return -1
	}
	return ee.ExitCode()
}

// git runs git in the repository's root and returns its standard output.
func (r *Repo) git(args ...string) (string, error) {
	return r.gitInput(nil, args...)
}

func (r *Repo) gitInput(stdin []byte, args ...string) (string, error) {
	full := append([]string{"-C", r.root}, args...)
	cmd := exec.Command("git", full...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	start := time.Now()
	err := cmd.Run()
	slog.Debug("git", "args", args, "took", time.Since(start), "err", err)
	if err != nil {
		return "", &gitError{args: args, stderr: stderr.String(), err: err}
	}
	return stdout.String(), nil
}
