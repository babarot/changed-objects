package repo

import (
	"bufio"
	"fmt"
	"log/slog"
	"strings"
)

// RangeOptions says which two commits to compare.
type RangeOptions struct {
	// Base is the commit to compare with. When empty, it is chosen from
	// BaseBranch and Head (see ResolveRange).
	Base string
	// MergeBase compares with the merge base of Base and Head instead of
	// Base itself. It has no effect when Base is empty.
	MergeBase bool
	// Head is the commit to compare. When empty, it is HEAD.
	Head string
	// BaseBranch is the branch on origin to compare with when Base is
	// empty. When empty, it is the branch refs/remotes/origin/HEAD points
	// at, or main when that ref is missing.
	BaseBranch string
}

// Range is the two commits to compare, by their object IDs. An empty Base is
// the empty tree, for a head that has no parent.
type Range struct {
	Base string
	Head string
}

// ResolveRange decides the two commits to compare.
//
// With Base, it compares with Base itself, or with the merge base of Base and
// Head when MergeBase is set. Without Base, it takes the merge base of
// refs/remotes/origin/<BaseBranch> and Head; when that is Head itself, Head is
// already on the branch, and it compares with Head's first parent instead.
func (r *Repo) ResolveRange(opt RangeOptions) (Range, error) {
	headRev := opt.Head
	if headRev == "" {
		headRev = "HEAD"
	}
	head, err := r.commit(headRev)
	if err != nil {
		return Range{}, err
	}

	if opt.Base != "" {
		base, err := r.commit(opt.Base)
		if err != nil {
			return Range{}, err
		}
		if !opt.MergeBase {
			slog.Debug("comparing with --base", "base", base, "head", head)
			return Range{Base: base, Head: head}, nil
		}
		mb, err := r.mergeBase(base, head, fmt.Sprintf("--base %s and the head", opt.Base))
		if err != nil {
			return Range{}, err
		}
		slog.Debug("comparing with the merge base of --base and the head", "base", mb, "head", head)
		return Range{Base: mb, Head: head}, nil
	}

	branch, err := r.baseBranch(opt.BaseBranch)
	if err != nil {
		return Range{}, err
	}
	ref := "refs/remotes/origin/" + branch
	remote, err := r.commit(ref)
	if err != nil {
		return Range{}, fmt.Errorf("%s does not exist: fetch it, or pass --base-branch or --base", ref)
	}
	mb, err := r.mergeBase(remote, head, "origin/"+branch+" and the head")
	if err != nil {
		return Range{}, err
	}
	if mb != head {
		slog.Debug("comparing with the merge base", "branch", branch, "base", mb, "head", head)
		return Range{Base: mb, Head: head}, nil
	}

	parent, err := r.firstParent(head)
	if err != nil {
		return Range{}, err
	}
	slog.Debug("the head is on the base branch: comparing with its first parent", "branch", branch, "base", parent, "head", head)
	return Range{Base: parent, Head: head}, nil
}

// commit resolves rev to the object ID of a commit.
func (r *Repo) commit(rev string) (string, error) {
	if strings.HasPrefix(rev, "-") {
		return "", fmt.Errorf("invalid revision %q", rev)
	}
	out, err := r.git("rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("%q does not resolve to a commit", rev)
	}
	return strings.TrimSpace(out), nil
}

// baseBranch returns name, or the branch origin/HEAD points at, or main.
func (r *Repo) baseBranch(name string) (string, error) {
	if name != "" {
		return name, nil
	}
	out, err := r.git("symbolic-ref", "--quiet", "refs/remotes/origin/HEAD")
	if err != nil {
		if exitCode(err) == 1 {
			// origin/HEAD is missing, as it is in a CI checkout
			return "main", nil
		}
		return "", err
	}
	return strings.TrimPrefix(strings.TrimSpace(out), "refs/remotes/origin/"), nil
}

// mergeBase returns the best common ancestor of a and b. what names the two
// commits for the error message.
func (r *Repo) mergeBase(a, b, what string) (string, error) {
	out, err := r.git("merge-base", a, b)
	if err == nil {
		return strings.TrimSpace(out), nil
	}
	if exitCode(err) != 1 {
		return "", err
	}
	if r.shallow() {
		return "", fmt.Errorf("cannot find the merge base of %s, because the clone is shallow: clone with full history (fetch-depth: 0), or pass --base", what)
	}
	return "", fmt.Errorf("%s have no common ancestor", what)
}

// firstParent returns the first parent of commit, or "" when the commit
// object names no parent. A parent the commit names but the repository does
// not have, as at the boundary of a shallow clone, is an error.
func (r *Repo) firstParent(commit string) (string, error) {
	out, err := r.git("cat-file", "commit", commit)
	if err != nil {
		return "", err
	}
	var parent string
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			break // end of the header
		}
		if p, ok := strings.CutPrefix(line, "parent "); ok {
			parent = p
			break
		}
	}
	if parent == "" {
		slog.Debug("the head has no parent: comparing with the empty tree", "head", commit)
		return "", nil
	}
	if _, err := r.git("cat-file", "-e", parent+"^{commit}"); err != nil {
		if r.shallow() {
			return "", fmt.Errorf("the parent of %s is not in the repository, because the clone is shallow: clone with full history (fetch-depth: 0), or pass --base", short(commit))
		}
		return "", fmt.Errorf("the parent %s of %s is missing from the repository", short(parent), short(commit))
	}
	return parent, nil
}

func (r *Repo) shallow() bool {
	out, err := r.git("rev-parse", "--is-shallow-repository")
	return err == nil && strings.TrimSpace(out) == "true"
}

func short(id string) string {
	if len(id) > 7 {
		return id[:7]
	}
	return id
}
