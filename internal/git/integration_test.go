package git

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	gocmp "github.com/google/go-cmp/cmp"

	"github.com/babarot/changed-objects/internal/gittest"
)

// openSorted runs Open on the repository and sorts the result by path, since
// the order of a tree diff is not part of what these tests pin.
func openSorted(t *testing.T, r *gittest.Repo, mergeBase string) []Change {
	t.Helper()
	got, err := Open(Config{Path: r.Dir, DefaultBranch: "main", MergeBase: mergeBase})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	slices.SortFunc(got, func(a, b Change) int { return cmp.Compare(a.Path, b.Path) })
	return got
}

func assertChanges(t *testing.T, got, want []Change) {
	t.Helper()
	if diff := gocmp.Diff(want, got); diff != "" {
		t.Errorf("changes mismatch (-want +got):\n%s", diff)
	}
}

// A push to main in CI: the base is the commit before HEAD, so only the last
// commit counts.
func TestIntegration_MainUsesPreviousCommit(t *testing.T) {
	t.Parallel()
	r := gittest.New(t)
	r.Write(map[string]string{"a.txt": "a"})
	r.Commit("first")
	r.Write(map[string]string{"b.txt": "b"})
	r.Commit("second")

	got := openSorted(t, r, "")
	assertChanges(t, got, []Change{{Path: "b.txt", Type: Addition}})
}

// A pull request branch with two commits on top of a pushed main: both
// commits count.
func TestIntegration_FeatureBranchDiffsAgainstOriginMain(t *testing.T) {
	t.Parallel()
	r := gittest.New(t)
	r.Write(map[string]string{"base.txt": "base"})
	r.Commit("base")
	r.Push()
	r.Git("checkout", "--quiet", "-b", "feature")
	r.Write(map[string]string{"f1.txt": "1"})
	r.Commit("f1")
	r.Write(map[string]string{"f2.txt": "2"})
	r.Commit("f2")

	got := openSorted(t, r, "")
	assertChanges(t, got, []Change{
		{Path: "f1.txt", Type: Addition},
		{Path: "f2.txt", Type: Addition},
	})
}

// A local main that points at the same commit as the feature branch, for
// example after a fast-forward merge of the feature into local main. The
// feature branch is still a feature branch, so the diff is against origin/main.
func TestIntegration_LocalMainAtFeatureCommit(t *testing.T) {
	t.Parallel()
	r := gittest.New(t)
	r.Write(map[string]string{"base.txt": "base"})
	r.Commit("base")
	r.Push()
	r.Git("checkout", "--quiet", "-b", "feature")
	r.Write(map[string]string{"f1.txt": "1"})
	r.Commit("f1")
	r.Write(map[string]string{"f2.txt": "2"})
	r.Commit("f2")
	r.Git("branch", "-f", "main", "HEAD")

	got := openSorted(t, r, "")
	assertChanges(t, got, []Change{
		{Path: "f1.txt", Type: Addition},
		{Path: "f2.txt", Type: Addition},
	})
}

// A CI checkout of a pull request: HEAD is detached and no local branch
// points at it. The base is origin/main.
func TestIntegration_DetachedHead(t *testing.T) {
	t.Parallel()
	r := gittest.New(t)
	r.Write(map[string]string{"base.txt": "base"})
	r.Commit("base")
	r.Push()
	r.Git("checkout", "--quiet", "-b", "feature")
	r.Write(map[string]string{"f1.txt": "1"})
	r.Commit("f1")
	r.Write(map[string]string{"f2.txt": "2"})
	r.Commit("f2")
	r.Git("checkout", "--quiet", "--detach")
	r.Git("branch", "--quiet", "-D", "feature")

	got := openSorted(t, r, "")
	assertChanges(t, got, []Change{
		{Path: "f1.txt", Type: Addition},
		{Path: "f2.txt", Type: Addition},
	})
}

// Main moved on after the branch was cut. With MergeBase the base is the fork
// point, so only the branch's own changes show. Without it the base is the new
// origin/main tip.
func TestIntegration_MainMovedOnAfterBranchCut(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) *gittest.Repo {
		r := gittest.New(t)
		r.Write(map[string]string{"base.txt": "base"})
		r.Commit("base")
		r.Push()
		r.Git("checkout", "--quiet", "-b", "feature")
		r.Write(map[string]string{"f1.txt": "1"})
		r.Commit("f1")
		r.Git("checkout", "--quiet", "main")
		r.Write(map[string]string{"main-new.txt": "m"})
		r.Commit("main moved on")
		r.Push()
		r.Git("checkout", "--quiet", "feature")
		return r
	}

	t.Run("with merge-base", func(t *testing.T) {
		t.Parallel()
		got := openSorted(t, setup(t), "origin/main")
		assertChanges(t, got, []Change{{Path: "f1.txt", Type: Addition}})
	})

	t.Run("without merge-base", func(t *testing.T) {
		t.Parallel()
		got := openSorted(t, setup(t), "")
		// NOTE: main's new commit shows up as a deletion, because the diff
		// goes from the origin/main tip to HEAD, not from their fork point.
		// A changed-files list for a pull request should not contain it.
		assertChanges(t, got, []Change{
			{Path: "f1.txt", Type: Addition},
			{Path: "main-new.txt", Type: Deletion},
		})
	})
}

// A clone whose origin has master as its default branch and no main, while
// the tool is told main: the base falls back to refs/remotes/origin/HEAD.
func TestIntegration_FallbackToOriginHead(t *testing.T) {
	t.Parallel()
	r := gittest.New(t)
	r.Write(map[string]string{"base.txt": "base"})
	r.Commit("base")
	r.Git("push", "--quiet", "origin", "HEAD:master")
	r.Git("remote", "set-head", "origin", "master")
	r.Git("checkout", "--quiet", "-b", "feature")
	r.Write(map[string]string{"f1.txt": "1"})
	r.Commit("f1")

	got := openSorted(t, r, "")
	// NOTE: the wrong DefaultBranch is silently accepted and origin/HEAD is
	// used instead. The same fallback also hides a missing origin/main (for
	// example a shallow fetch) behind whatever origin/HEAD happens to be.
	assertChanges(t, got, []Change{{Path: "f1.txt", Type: Addition}})
}

// A repository with no remote: there is nothing to compare a feature branch
// with.
func TestIntegration_NoRemote(t *testing.T) {
	t.Parallel()
	r := gittest.New(t)
	r.Write(map[string]string{"base.txt": "base"})
	r.Commit("base")
	r.Git("checkout", "--quiet", "-b", "feature")
	r.Write(map[string]string{"f1.txt": "1"})
	r.Commit("f1")
	r.Git("remote", "remove", "origin")

	_, err := Open(Config{Path: r.Dir, DefaultBranch: "main"})
	if err == nil {
		t.Fatal("Open() error = nil, want an error")
	}
	for _, want := range []string{"refs/remotes/origin/main", "refs/remotes/origin/HEAD", "--default-branch"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Open() error = %q, want it to mention %q", err, want)
		}
	}
}

// The very first commit of a repository on main has no parent to compare with.
func TestIntegration_SingleCommitOnMain(t *testing.T) {
	t.Parallel()
	r := gittest.New(t)
	r.Write(map[string]string{"a.txt": "a"})
	r.Commit("first")

	// NOTE: a root commit has every file as an addition, so an empty-tree
	// base would be a more useful answer than an error.
	_, err := Open(Config{Path: r.Dir, DefaultBranch: "main"})
	if err == nil {
		t.Fatal("Open() error = nil, want an error")
	}
	if want := "has no parent commit to compare with"; !strings.Contains(err.Error(), want) {
		t.Errorf("Open() error = %q, want it to contain %q", err, want)
	}
}

// One commit that adds, modifies and deletes a file.
func TestIntegration_ChangeTypes(t *testing.T) {
	t.Parallel()
	r := gittest.New(t)
	r.Write(map[string]string{"mod.txt": "old", "del.txt": "gone"})
	r.Commit("base")
	r.Write(map[string]string{"add.txt": "new", "mod.txt": "new"})
	r.Remove("del.txt")
	r.Commit("change")

	got := openSorted(t, r, "")
	assertChanges(t, got, []Change{
		{Path: "add.txt", Type: Addition},
		{Path: "del.txt", Type: Deletion},
		{Path: "mod.txt", Type: Modification},
	})
}

// A rename (git mv) in one commit.
func TestIntegration_Rename(t *testing.T) {
	t.Parallel()
	r := gittest.New(t)
	r.Write(map[string]string{"old.txt": "same content"})
	r.Commit("base")
	r.Git("mv", "old.txt", "new.txt")
	r.Commit("rename")

	got := openSorted(t, r, "")
	// NOTE: a rename is reported as a deletion of the old path plus an
	// addition of the new one, because rename detection is not used. Callers
	// cannot tell it from an unrelated delete and add.
	assertChanges(t, got, []Change{
		{Path: "new.txt", Type: Addition},
		{Path: "old.txt", Type: Deletion},
	})
}
