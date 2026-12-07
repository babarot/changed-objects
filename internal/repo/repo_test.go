package repo

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/babarot/changed-objects/internal/gittest"
)

func open(t *testing.T, dir string) *Repo {
	t.Helper()
	r, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func resolve(t *testing.T, g *gittest.Repo, opt RangeOptions) Range {
	t.Helper()
	rg, err := open(t, g.Dir).ResolveRange(opt)
	if err != nil {
		t.Fatalf("ResolveRange(%+v): %v", opt, err)
	}
	return rg
}

func resolveErr(t *testing.T, dir string, opt RangeOptions) string {
	t.Helper()
	_, err := open(t, dir).ResolveRange(opt)
	if err == nil {
		t.Fatalf("ResolveRange(%+v): want an error", opt)
	}
	return err.Error()
}

func wantRange(t *testing.T, got Range, base, head string) {
	t.Helper()
	if got.Base != base || got.Head != head {
		t.Errorf("range = %s..%s, want %s..%s", short(got.Base), short(got.Head), short(base), short(head))
	}
}

// history makes main with commits a and b, pushed to origin.
func history(t *testing.T) (g *gittest.Repo, a, b string) {
	g = gittest.New(t)
	g.Write(map[string]string{"a.txt": "a"})
	a = g.Commit("a")
	g.Write(map[string]string{"b.txt": "b"})
	b = g.Commit("b")
	g.Push()
	return g, a, b
}

func TestResolveRangeOnBaseBranch(t *testing.T) {
	g, a, b := history(t)
	wantRange(t, resolve(t, g, RangeOptions{}), a, b)
}

func TestResolveRangeDetachedOnBaseBranch(t *testing.T) {
	// A tag push or a checkout of a commit of main: HEAD is detached at a
	// commit main already has
	g, a, b := history(t)
	g.Git("checkout", "--quiet", "--detach", b)
	wantRange(t, resolve(t, g, RangeOptions{}), a, b)
}

func TestResolveRangeOnBranch(t *testing.T) {
	g, _, b := history(t)
	g.Git("checkout", "--quiet", "-b", "feature")
	g.Write(map[string]string{"f.txt": "f"})
	f := g.Commit("f")
	// main moves on after the branch was cut
	g.Git("checkout", "--quiet", "main")
	g.Write(map[string]string{"m.txt": "m"})
	g.Commit("m")
	g.Push()
	g.Git("checkout", "--quiet", "feature")

	wantRange(t, resolve(t, g, RangeOptions{}), b, f)
}

func TestResolveRangePullRequestMergeCommit(t *testing.T) {
	// actions/checkout checks out the commit that merges the PR into its base
	g, _, _ := history(t)
	g.Git("checkout", "--quiet", "-b", "feature")
	g.Write(map[string]string{"f.txt": "f"})
	g.Commit("f")
	g.Git("checkout", "--quiet", "main")
	g.Write(map[string]string{"m.txt": "m"})
	m := g.Commit("m")
	g.Push()
	g.Git("checkout", "--quiet", "--detach", m)
	g.Git("merge", "--quiet", "--no-ff", "-m", "merge", "feature")
	merge := g.Git("rev-parse", "HEAD")

	wantRange(t, resolve(t, g, RangeOptions{}), m, merge)
	// The same range, as the action passes it
	wantRange(t, resolve(t, g, RangeOptions{Base: "HEAD^1"}), m, merge)
}

func TestResolveRangeMergeCommitPushedToMain(t *testing.T) {
	// A push to main of the commit that merges a pull request: the head is on
	// main, so it is compared with its first parent, which is main before the
	// merge
	g, _, b := history(t)
	g.Git("checkout", "--quiet", "-b", "feature")
	g.Write(map[string]string{"f.txt": "f"})
	g.Commit("f")
	g.Git("checkout", "--quiet", "main")
	g.Git("merge", "--quiet", "--no-ff", "-m", "merge", "feature")
	merge := g.Git("rev-parse", "HEAD")
	g.Push()

	rg := resolve(t, g, RangeOptions{})
	wantRange(t, rg, b, merge)
	changes, err := open(t, g.Dir).Diff(rg)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Change{{Path: "f.txt", Type: Added}}; !reflect.DeepEqual(changes, want) {
		t.Errorf("changes = %+v, want %+v", changes, want)
	}
}

func TestResolveRangeBaseBranch(t *testing.T) {
	g, _, b := history(t)
	g.Git("checkout", "--quiet", "-b", "release")
	g.Write(map[string]string{"r.txt": "r"})
	r := g.Commit("r")
	g.Push()
	g.Git("checkout", "--quiet", "-b", "fix")
	g.Write(map[string]string{"x.txt": "x"})
	x := g.Commit("x")

	wantRange(t, resolve(t, g, RangeOptions{}), b, x)
	wantRange(t, resolve(t, g, RangeOptions{BaseBranch: "release"}), r, x)
}

func TestResolveRangeOriginHEAD(t *testing.T) {
	g, _, _ := history(t)
	g.Git("checkout", "--quiet", "-b", "develop")
	g.Write(map[string]string{"d.txt": "d"})
	d := g.Commit("d")
	g.Push()
	g.Git("remote", "set-head", "origin", "develop")
	g.Git("checkout", "--quiet", "-b", "topic")
	g.Write(map[string]string{"t.txt": "t"})
	tc := g.Commit("t")

	wantRange(t, resolve(t, g, RangeOptions{}), d, tc)
}

func TestResolveRangeMissingBaseBranch(t *testing.T) {
	g, _, _ := history(t)
	msg := resolveErr(t, g.Dir, RangeOptions{BaseBranch: "nope"})
	if !strings.Contains(msg, "refs/remotes/origin/nope does not exist") {
		t.Errorf("error = %q", msg)
	}
}

func TestResolveRangeExplicitBase(t *testing.T) {
	g, a, b := history(t)
	wantRange(t, resolve(t, g, RangeOptions{Base: a}), a, b)
	// A force push back to an ancestor: the base is not an ancestor of the
	// head, and is compared as it is
	wantRange(t, resolve(t, g, RangeOptions{Base: b, Head: a}), b, a)
	// With --merge-base, the merge base of b and a is a itself
	wantRange(t, resolve(t, g, RangeOptions{Base: b, Head: a, MergeBase: true}), a, a)
}

func TestResolveRangeMergeBaseWithStaleBase(t *testing.T) {
	// The PR's base SHA, when the base branch moved on since the branch was cut
	g, _, b := history(t)
	g.Git("checkout", "--quiet", "-b", "feature")
	g.Write(map[string]string{"f.txt": "f"})
	f := g.Commit("f")
	g.Git("checkout", "--quiet", "main")
	g.Write(map[string]string{"m.txt": "m"})
	m := g.Commit("m")
	g.Git("checkout", "--quiet", "feature")

	wantRange(t, resolve(t, g, RangeOptions{Base: m, MergeBase: true}), b, f)
	wantRange(t, resolve(t, g, RangeOptions{Base: m}), m, f)
}

func TestResolveRangeBadRevision(t *testing.T) {
	g, _, _ := history(t)
	for _, opt := range []RangeOptions{{Base: "nope"}, {Head: "nope"}, {Base: "--output=x"}} {
		msg := resolveErr(t, g.Dir, opt)
		if !strings.Contains(msg, "nope") && !strings.Contains(msg, "invalid revision") {
			t.Errorf("ResolveRange(%+v): error = %q", opt, msg)
		}
	}
}

func TestResolveRangeRootCommit(t *testing.T) {
	g := gittest.New(t)
	g.Write(map[string]string{"a.txt": "a", "d/b.txt": "b"})
	a := g.Commit("a")
	g.Push()

	rg := resolve(t, g, RangeOptions{})
	wantRange(t, rg, "", a)
	changes, err := open(t, g.Dir).Diff(rg)
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{{Path: "a.txt", Type: Added}, {Path: "d/b.txt", Type: Added}}
	if !reflect.DeepEqual(changes, want) {
		t.Errorf("changes = %+v, want %+v", changes, want)
	}
}

func TestResolveRangeShallow(t *testing.T) {
	g, _, _ := history(t)
	g.Git("checkout", "--quiet", "-b", "feature")
	g.Write(map[string]string{"f.txt": "f"})
	g.Commit("f")
	g.Git("push", "--quiet", "origin", "feature")
	g.Git("checkout", "--quiet", "main")
	g.Write(map[string]string{"m.txt": "m"})
	g.Commit("m")
	g.Push()

	// A push to main with the default depth of actions/checkout: HEAD names a
	// parent the clone does not have
	dir := filepath.Join(t.TempDir(), "shallow")
	gittest.Run(t, ".", "clone", "--quiet", "--depth", "1", "--no-single-branch", "file://"+g.Origin, dir)
	msg := resolveErr(t, dir, RangeOptions{})
	if !strings.Contains(msg, "shallow") || !strings.Contains(msg, "fetch-depth: 0") {
		t.Errorf("on main: error = %q", msg)
	}

	// A branch whose merge base with main is beyond the depth
	gittest.Run(t, dir, "checkout", "--quiet", "feature")
	msg = resolveErr(t, dir, RangeOptions{})
	if !strings.Contains(msg, "merge base") || !strings.Contains(msg, "fetch-depth: 0") {
		t.Errorf("on a branch: error = %q", msg)
	}
}

func TestDiff(t *testing.T) {
	g := gittest.New(t)
	g.Write(map[string]string{
		"keep.txt":         "keep",
		"mod.txt":          "before",
		"del.txt":          "gone",
		"old/name.txt":     strings.Repeat("same content\n", 20),
		"with space/a.txt": "a",
	})
	base := g.Commit("base")
	g.Write(map[string]string{
		"mod.txt":          "after",
		"new.txt":          "new",
		"with space/a.txt": "b",
		"new/name.txt":     strings.Repeat("same content\n", 20),
		"line\nbreak.txt":  "x",
	})
	g.Remove("del.txt", "old/name.txt")
	if err := os.Remove(filepath.Join(g.Dir, "keep.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("mod.txt", filepath.Join(g.Dir, "keep.txt")); err != nil {
		t.Fatal(err)
	}
	head := g.Commit("head")

	changes, err := open(t, g.Dir).Diff(Range{Base: base, Head: head})
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{
		{Path: "del.txt", Type: Deleted},
		{Path: "keep.txt", Type: Modified}, // a file that became a symlink (T)
		{Path: "line\nbreak.txt", Type: Added},
		{Path: "mod.txt", Type: Modified},
		{Path: "new.txt", Type: Added},
		{Path: "new/name.txt", From: "old/name.txt", Type: Renamed},
		{Path: "with space/a.txt", Type: Modified},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Errorf("changes =\n%+v\nwant\n%+v", changes, want)
	}
}

func TestDiffIgnoresUserSettings(t *testing.T) {
	g := gittest.New(t)
	g.Write(map[string]string{"sub/a.txt": strings.Repeat("a\n", 20), "top.txt": "t"})
	base := g.Commit("base")
	g.Git("mv", "sub/a.txt", "sub/b.txt")
	g.Write(map[string]string{"top.txt": "u"})
	head := g.Commit("head")
	// Settings that change what git diff prints
	g.Git("config", "diff.relative", "true")
	g.Git("config", "diff.renames", "false")
	g.Git("config", "diff.noprefix", "true")
	g.Git("config", "diff.external", "false")

	// From a subdirectory, too
	changes, err := open(t, filepath.Join(g.Dir, "sub")).Diff(Range{Base: base, Head: head})
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{
		{Path: "sub/b.txt", From: "sub/a.txt", Type: Renamed},
		{Path: "top.txt", Type: Modified},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Errorf("changes = %+v, want %+v", changes, want)
	}
}

func TestDiffSubmoduleIgnoredByConfig(t *testing.T) {
	sub := gittest.New(t)
	sub.Write(map[string]string{"s.txt": "1"})
	sub.Commit("s1")
	sub.Push()

	g := gittest.New(t)
	g.Git("-c", "protocol.file.allow=always", "submodule", "--quiet", "add", sub.Origin, "mod")
	base := g.Commit("add submodule")
	sub.Write(map[string]string{"s.txt": "2"})
	sub.Commit("s2")
	sub.Push()
	g.Git("-C", "mod", "pull", "--quiet", "origin", "main")
	g.Commit("bump submodule")
	// Set after the bump is committed, since git add skips a submodule set to
	// be ignored
	g.Git("config", "-f", ".gitmodules", "submodule.mod.ignore", "all")
	g.Git("config", "diff.ignoreSubmodules", "all")
	head := g.Commit("ignore the submodule")

	changes, err := open(t, g.Dir).Diff(Range{Base: base, Head: head})
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{{Path: ".gitmodules", Type: Modified}, {Path: "mod", Type: Modified}}
	if !reflect.DeepEqual(changes, want) {
		t.Errorf("changes = %+v, want %+v", changes, want)
	}
}

func TestParseNameStatus(t *testing.T) {
	if _, err := parseNameStatus("C75\x00a\x00b\x00"); err == nil {
		t.Error("a copy: want an error")
	}
	if _, err := parseNameStatus("M\x00"); err == nil {
		t.Error("a status without a path: want an error")
	}
	got, err := parseNameStatus("")
	if err != nil || len(got) != 0 {
		t.Errorf("empty output = %v, %v", got, err)
	}
}

func TestOpenFromSubdirectory(t *testing.T) {
	g, _, _ := history(t)
	g.Write(map[string]string{"d/e/f.txt": "f"})
	r := open(t, filepath.Join(g.Dir, "d", "e"))
	want, err := filepath.EvalSymlinks(g.Dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := filepath.EvalSymlinks(r.Root())
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("Root() = %s, want %s", got, want)
	}
	if _, err := Open(t.TempDir()); err == nil {
		t.Error("Open outside a repository: want an error")
	}
}

func TestTree(t *testing.T) {
	g := gittest.New(t)
	g.Write(map[string]string{"root.tf": "", "a/b/main.tf": "", "a/b/c/x.json": "", "a/readme.md": ""})
	head := g.Commit("files")

	// Read from a subdirectory: paths are still from the root
	tree, err := open(t, filepath.Join(g.Dir, "a")).Tree(head)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{".", "a", "a/b", "a/b/c"} {
		if !tree.HasDir(d) {
			t.Errorf("HasDir(%q) = false", d)
		}
	}
	for _, d := range []string{"b", "a/x", "a/b/main.tf"} {
		if tree.HasDir(d) {
			t.Errorf("HasDir(%q) = true", d)
		}
	}
	for dir, want := range map[string][]string{".": {"root.tf"}, "a": {"readme.md"}, "a/b": {"main.tf"}, "a/b/c": {"x.json"}} {
		if got := tree.Files(dir); !reflect.DeepEqual(got, want) {
			t.Errorf("Files(%q) = %v, want %v", dir, got, want)
		}
	}

	empty, err := open(t, g.Dir).Tree("")
	if err != nil {
		t.Fatal(err)
	}
	if !empty.HasDir(".") || empty.HasDir("a") || len(empty.Files(".")) != 0 {
		t.Error("the empty tree should have only the root, with no files")
	}
}

func TestNewTree(t *testing.T) {
	tree := NewTree("a/b/main.tf", "top.txt")
	if !tree.HasDir("a") || !tree.HasDir("a/b") || !reflect.DeepEqual(tree.Files("."), []string{"top.txt"}) {
		t.Errorf("NewTree = %+v", tree.files)
	}
}

func TestParseType(t *testing.T) {
	for _, tt := range []Type{Added, Modified, Deleted, Renamed} {
		got, err := ParseType(tt.String())
		if err != nil || got != tt {
			t.Errorf("ParseType(%q) = %v, %v", tt.String(), got, err)
		}
	}
	if _, err := ParseType("copied"); err == nil {
		t.Error("ParseType(copied): want an error")
	}
}
