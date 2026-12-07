package git

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/utils/merkletrie"
)

type Config struct {
	repo *git.Repository

	Path          string
	DefaultBranch string
	MergeBase     string
}

type Change struct {
	Path string
	Type Type
}

// repoOperator abstracts repository operations for testability.
type repoOperator interface {
	currentCommit() (*object.Commit, error)
	previousCommit() (*object.Commit, error)
	remoteCommit(name string) (*object.Commit, error)
	mergeBaseCommit(baseRev, commitRev string) (*object.Commit, error)
	getDefaultBranch() (string, error)
	// headBranchName returns the short name of the branch HEAD points at, or ""
	// when HEAD is detached.
	headBranchName() (string, error)
	getChanges(from, to *object.Commit) ([]Change, error)
}

func Open(cfg Config) ([]Change, error) {
	repo, err := git.PlainOpen(cfg.Path)
	if err != nil {
		return []Change{}, fmt.Errorf("cannot open repository: %w", err)
	}
	cfg.repo = repo
	return resolveChanges(cfg.DefaultBranch, cfg.MergeBase, cfg)
}

func resolveChanges(defaultBranch, mergeBase string, r repoOperator) ([]Change, error) {
	currentBranch, err := r.headBranchName()
	if err != nil {
		return []Change{}, err
	}
	log.Printf("[TRACE] Getting current branch: %s", currentBranch)

	var base *object.Commit

	switch currentBranch {
	case defaultBranch:
		log.Printf("[DEBUG] Getting previous HEAD commit")
		prev, err := r.previousCommit()
		if err != nil {
			return []Change{}, err
		}
		base = prev
	default:
		log.Printf("[DEBUG] Getting remote commit")
		remote, err := r.remoteCommit("origin/" + defaultBranch)
		if err != nil {
			return []Change{}, err
		}
		base = remote
	}

	if base == nil {
		db, err := r.getDefaultBranch()
		if err != nil {
			return []Change{}, fmt.Errorf("neither refs/remotes/origin/%s nor refs/remotes/origin/HEAD exists (%w): fetch the default branch or pass --default-branch", defaultBranch, err)
		}
		log.Printf("[DEBUG] base is nil. So get remote commit from %q", db)
		remote, err := r.remoteCommit(db)
		if err != nil {
			return []Change{}, err
		}
		base = remote
	}

	if base == nil {
		return []Change{}, fmt.Errorf("cannot find a base commit to compare with: refs/remotes/origin/%s and the ref origin/HEAD points at do not resolve to a commit: fetch the default branch or pass --default-branch", defaultBranch)
	}

	if len(mergeBase) > 0 {
		log.Printf("[DEBUG] Comparing with merge-base")
		mb, err := r.mergeBaseCommit(mergeBase, "HEAD")
		if err != nil {
			return []Change{}, err
		}
		if mb != nil {
			base = mb
		}
	}

	log.Printf("[DEBUG] Getting current commit")
	current, err := r.currentCommit()
	if err != nil {
		return []Change{}, err
	}

	return r.getChanges(base, current)
}

func (c Config) currentCommit() (*object.Commit, error) {
	ref, err := c.repo.Head()
	if err != nil {
		return nil, err
	}

	log.Printf("[DEBUG] %s: get commit", ref.Name().String())
	return c.repo.CommitObject(ref.Hash())
}

func (c Config) previousCommit() (*object.Commit, error) {
	head, err := c.currentCommit()
	if err != nil {
		return nil, err
	}
	if head.NumParents() == 0 {
		return nil, fmt.Errorf("HEAD (%s) has no parent commit to compare with", head.Hash.String()[:7])
	}
	return head.Parent(0)
}

func (c Config) remoteCommit(name string) (*object.Commit, error) {
	refs, err := c.repo.References()
	if err != nil {
		return nil, err
	}

	var cmt *object.Commit
	err = refs.ForEach(func(ref *plumbing.Reference) error {
		if ref.Name().String() == fmt.Sprintf("refs/remotes/%s", name) {
			commit, err := c.repo.CommitObject(ref.Hash())
			if err != nil {
				return err
			}
			log.Printf("[DEBUG] %s: get commit", ref.Name().String())
			cmt = commit
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return cmt, nil
}

// https://github.com/go-git/go-git/blob/master/_examples/merge_base/main.go
func (c Config) mergeBaseCommit(baseRev, commitRev string) (*object.Commit, error) {
	log.Printf("[DEBUG] baseRev: %s, commitRev: %s", baseRev, commitRev)

	// Get the hashes of the passed revisions
	var hashes []*plumbing.Hash
	for _, rev := range []string{baseRev, commitRev} {
		hash, err := c.repo.ResolveRevision(plumbing.Revision(rev))
		if err != nil {
			return nil, err
		}
		hashes = append(hashes, hash)
	}

	// Get the commits identified by the passed hashes
	var commits []*object.Commit
	for _, hash := range hashes {
		commit, err := c.repo.CommitObject(*hash)
		if err != nil {
			return nil, err
		}
		commits = append(commits, commit)
	}

	res, err := commits[0].MergeBase(commits[1])
	if err != nil {
		return nil, err
	}

	if len(res) == 0 {
		return nil, errors.New("failed to get merge-base")
	}

	return res[0], nil
}

type Type int

const (
	Addition Type = iota
	Deletion
	Modification
	Unknown
)

func (t Type) String() string {
	switch t {
	case Addition:
		return "added"
	case Deletion:
		return "deleted"
	case Modification:
		return "modified"
	default:
		return "unknown"
	}
}

func (t Type) MarshalJSON() ([]byte, error) {
	return json.Marshal(t.String())
}

func (c Config) getChanges(from, to *object.Commit) ([]Change, error) {
	log.Printf("[TRACE] git.getChanges: from %#v, to %#v\n", from, to)

	src, err := to.Tree()
	if err != nil {
		return []Change{}, err
	}

	dst, err := from.Tree()
	if err != nil {
		return []Change{}, err
	}

	changes, err := object.DiffTree(dst, src)
	if err != nil {
		return []Change{}, err
	}

	log.Printf("[DEBUG] a number of changes: %d", len(changes))

	var cs []Change
	for _, change := range changes {
		action, err := change.Action()
		if err != nil {
			return []Change{}, err
		}
		var ty Type
		var path string
		switch action {
		case merkletrie.Delete:
			ty = Deletion
			path = change.From.Name
		case merkletrie.Insert:
			ty = Addition
			path = change.To.Name
		case merkletrie.Modify:
			ty = Modification
			path = change.To.Name
		default:
			ty = Unknown
		}
		cs = append(cs, Change{
			Path: path,
			Type: ty,
		})
	}

	return cs, nil
}

// headBranchName returns the short branch name when HEAD is a symbolic ref to
// refs/heads/<branch>, and "" when HEAD is detached.
func (c Config) headBranchName() (string, error) {
	ref, err := c.repo.Reference(plumbing.HEAD, false)
	if err != nil {
		return "", err
	}
	if ref.Type() != plumbing.SymbolicReference || !ref.Target().IsBranch() {
		return "", nil
	}
	return ref.Target().Short(), nil
}

func (c Config) getDefaultBranch() (string, error) {
	name := "refs/remotes/origin/HEAD"
	ref, err := c.repo.Reference(plumbing.ReferenceName(name), true)
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, name)
	}
	return ref.Name().Short(), nil
}
