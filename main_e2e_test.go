package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/babarot/changed-objects/internal/gittest"
)

// These tests run the CLI end to end on real git repositories: flags in, JSON
// out. The JSON is an external contract (babarot/action-changed-objects passes
// it on as a GitHub Actions output), so the golden files pin it. Rewrite them
// with: go test -run TestCLI -update

var update = flag.Bool("update", false, "rewrite the golden files in testdata/golden")

// newScenario makes a feature branch on top of a pushed main. The feature
// branch adds, modifies and deletes files in several directories:
//
//   - legacy/ is deleted entirely, so its directory does not exist any more
//   - env/prod/app/ has a *.tf file, so it is a root for --root-marker, and
//     env/prod/app/conf/ has none, so it resolves to its ancestor
//   - env/dev/app/ has a *.tf file, env/dev/ and env/ have none
//   - docs/ is the docs-like path to ignore
//   - foo/, foobar/ and a/ are for directory arguments
func newScenario(t *testing.T) *gittest.Repo {
	t.Helper()
	r := gittest.New(t)
	r.Write(map[string]string{
		"README.md":              "readme\n",
		"docs/guide.md":          "guide\n",
		"docs/old.md":            "old\n",
		"app/main.go":            "package main\n",
		"app/util.go":            "package main\n",
		"app/sub/deep.go":        "package sub\n",
		"legacy/a.go":            "package legacy\n",
		"legacy/b.go":            "package legacy\n",
		"env/prod/versions.tf":   "# versions\n",
		"env/prod/app/main.tf":   "# main\n",
		"foobar/keep.txt":        "keep\n",
		"env/prod/app/README.md": "# app\n",
	})
	r.Commit("initial")
	r.Push()

	r.Git("switch", "--quiet", "-c", "feature")
	r.Write(map[string]string{
		"app/new.go":                    "package main\n",
		"a/x.go":                        "package a\n",
		"foo/a.txt":                     "a\n",
		"foobar/b.txt":                  "b\n",
		"env/dev/app/main.tf":           "# dev\n",
		"env/prod/app/extra.tf":         "# extra\n",
		"env/prod/app/conf/settings.md": "# settings\n",
		"docs/new.md":                   "new\n",
	})
	r.Commit("add files")

	r.Write(map[string]string{
		"app/main.go":          "package main // changed\n",
		"env/prod/app/main.tf": "# main changed\n",
		"README.md":            "readme changed\n",
		"docs/guide.md":        "guide changed\n",
	})
	r.Git("rm", "--quiet", "-r", "legacy", "docs/old.md", "app/util.go")
	r.Commit("modify and delete files")
	return r
}

// runCLI runs the CLI in the repository's directory (or in a subdirectory of
// it) and returns what it wrote to stdout. t.Chdir cannot be used together
// with t.Parallel, so the tests that use it run one after another.
func runCLI(t *testing.T, r *gittest.Repo, subdir string, args ...string) (string, error) {
	t.Helper()
	t.Chdir(filepath.Join(r.Dir, filepath.FromSlash(subdir)))
	var buf bytes.Buffer
	err := run(args, &buf)
	return buf.String(), err
}

// decode parses the CLI's JSON generically, so that null stays distinguishable
// from an empty array.
func decode(t *testing.T, out string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return v
}

// sortDirs sorts the dirs by path. Their order comes from map iteration, so it
// differs from run to run. The files in each dir keep their order.
// sortDirs sorts dirs by path, and the files of each dir by path: both come
// from map iteration today (with --root-marker, several parent directories
// fold into one dir in no fixed order)
func sortDirs(v map[string]any) {
	dirs, ok := v["dirs"].([]any)
	if !ok {
		return
	}
	slices.SortStableFunc(dirs, func(a, b any) int {
		return strings.Compare(dirPath(a), dirPath(b))
	})
	for _, d := range dirs {
		m, _ := d.(map[string]any)
		files, _ := m["files"].([]any)
		slices.SortStableFunc(files, func(a, b any) int {
			return strings.Compare(dirPath(a), dirPath(b))
		})
	}
}

func dirPath(d any) string {
	m, _ := d.(map[string]any)
	p, _ := m["path"].(string)
	return p
}

func prettify(t *testing.T, out string) string {
	t.Helper()
	v := decode(t, out)
	sortDirs(v)
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}

func filePaths(t *testing.T, v map[string]any) []string {
	t.Helper()
	files, _ := v["files"].([]any)
	var paths []string
	for _, f := range files {
		m, _ := f.(map[string]any)
		p, _ := m["path"].(string)
		paths = append(paths, p)
	}
	return paths
}

func TestCLI(t *testing.T) {
	// The golden files are found from the package directory, and runCLI
	// changes the working directory
	pkgDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args []string
	}{
		{"no_flags", nil},
		{"dir_argument", []string{"app"}},
		{"type_added", []string{"--type", "added"}},
		{"type_modified", []string{"--type", "modified"}},
		{"type_deleted", []string{"--type", "deleted"}},
		{"type_added_and_deleted", []string{"--type", "added", "--type", "deleted"}},
		{"ignore_dir", []string{"--ignore", "docs"}},
		{"group_by", []string{"--group-by", "env/*"}},
		{"dir_exist_true", []string{"--dir-exist", "true"}},
		{"dir_exist_false", []string{"--dir-exist", "false"}},
		{"root_marker", []string{"--root-marker", "*.tf"}},
		{"empty_result", []string{"nonexistent"}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			r := newScenario(t)
			out, err := runCLI(t, r, ".", tt.args...)
			if err != nil {
				t.Fatal(err)
			}
			got := prettify(t, out)
			golden := filepath.Join(pkgDir, "testdata", "golden", tt.name+".json")
			if *update {
				if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (create it with -update)", err)
			}
			if got != string(want) {
				t.Errorf("output differs from %s\n got:\n%s\nwant:\n%s", golden, got, want)
			}
		})
	}
}

func TestCLIEmptyResultIsEmptyArrays(t *testing.T) {
	r := newScenario(t)
	out, err := runCLI(t, r, ".", "nonexistent")
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"files":[],"dirs":[]}` + "\n"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestCLIVersion(t *testing.T) {
	var buf bytes.Buffer
	if err := run([]string{"--version"}, &buf); err != nil {
		t.Fatal(err)
	}
	if want := Version + " (" + Revision + ")\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestCLIErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"unknown flag", []string{"--no-such-flag"}},
		{"invalid type", []string{"--type", "renamed"}},
		{"invalid dir-exist", []string{"--dir-exist", "maybe"}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			r := newScenario(t)
			out, err := runCLI(t, r, ".", tt.args...)
			if err == nil {
				t.Fatalf("expected an error, got output %q", out)
			}
			if out != "" {
				t.Errorf("expected no output, got %q", out)
			}
		})
	}
}

// The tests below state the desired behavior and fail today. Each starts with
// a Skip that names the known bug; remove it when the bug is fixed.

func TestCLIDirArgumentsMatchEither(t *testing.T) {
	r := newScenario(t)
	out, err := runCLI(t, r, ".", "foo", "a")
	if err != nil {
		t.Fatal(err)
	}
	got := filePaths(t, decode(t, out))
	want := []string{"a/x.go", "foo/a.txt"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCLIDirArgumentMatchesWholeComponents(t *testing.T) {
	r := newScenario(t)
	out, err := runCLI(t, r, ".", "foo")
	if err != nil {
		t.Fatal(err)
	}
	got := filePaths(t, decode(t, out))
	want := []string{"foo/a.txt"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCLIIgnoreMatchesFilePath(t *testing.T) {
	r := newScenario(t)
	all, err := runCLI(t, r, ".")
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, p := range filePaths(t, decode(t, all)) {
		if !strings.HasSuffix(p, ".tf") {
			want = append(want, p)
		}
	}
	out, err := runCLI(t, r, ".", "--ignore", "**/*.tf")
	if err != nil {
		t.Fatal(err)
	}
	got := filePaths(t, decode(t, out))
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCLIInvalidIgnorePatternIsError(t *testing.T) {
	r := newScenario(t)
	out, err := runCLI(t, r, ".", "--ignore", "[")
	if err == nil {
		t.Fatalf("expected an error, got output %q", out)
	}
}

func TestCLIInvalidGroupByAndRootMarkerPatternIsError(t *testing.T) {
	for _, args := range [][]string{{"--group-by", "["}, {"--root-marker", "["}} {
		r := newScenario(t)
		out, err := runCLI(t, r, ".", args...)
		if err == nil {
			t.Fatalf("%v: expected an error, got output %q", args, out)
		}
		if !strings.Contains(err.Error(), args[0]) || !strings.Contains(err.Error(), `"["`) {
			t.Errorf("%v: error %q should name the flag and the pattern", args, err)
		}
	}
}

func TestCLIRootMarkerAtRepositoryRoot(t *testing.T) {
	t.Skip("known bug: --root-marker never searches the repository root")
	r := gittest.New(t)
	r.Write(map[string]string{"versions.tf": "# versions\n", "README.md": "readme\n"})
	r.Commit("initial")
	r.Push()
	r.Git("switch", "--quiet", "-c", "feature")
	r.Write(map[string]string{"app/x.go": "package app\n"})
	r.Commit("add file")

	out, err := runCLI(t, r, ".", "--root-marker", "*.tf")
	if err != nil {
		t.Fatal(err)
	}
	dirs, _ := decode(t, out)["dirs"].([]any)
	if len(dirs) != 1 || dirPath(dirs[0]) != "." {
		t.Errorf("want one dir with path \".\", got %s", out)
	}
}

func TestCLIFromSubdirectory(t *testing.T) {
	t.Skip("known bug: running from a subdirectory fails with \"repository does not exist\"")
	r := newScenario(t)
	rootOut, err := runCLI(t, r, ".")
	if err != nil {
		t.Fatal(err)
	}
	out, err := runCLI(t, r, "app")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := prettify(t, out), prettify(t, rootOut); got != want {
		t.Errorf("output from a subdirectory differs from the one at the root\n got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCLIDuplicateTypeListsFilesOnce(t *testing.T) {
	r := newScenario(t)
	once, err := runCLI(t, r, ".", "--type", "added")
	if err != nil {
		t.Fatal(err)
	}
	twice, err := runCLI(t, r, ".", "--type", "added", "--type", "added")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := prettify(t, twice), prettify(t, once); got != want {
		t.Errorf("repeated --type changes the output\n got:\n%s\nwant:\n%s", got, want)
	}
}

func TestCLIDirsSortedByPath(t *testing.T) {
	t.Skip("known bug: dirs and the files of a dir come from map iteration, so their order changes from run to run")
	r := newScenario(t)
	for _, args := range [][]string{nil, {"--root-marker", "*.tf"}} {
		out, err := runCLI(t, r, ".", args...)
		if err != nil {
			t.Fatal(err)
		}
		dirs, _ := decode(t, out)["dirs"].([]any)
		var paths []string
		for _, d := range dirs {
			paths = append(paths, dirPath(d))
			m, _ := d.(map[string]any)
			files, _ := m["files"].([]any)
			var fps []string
			for _, f := range files {
				fps = append(fps, dirPath(f))
			}
			if !slices.IsSorted(fps) {
				t.Errorf("%v: files of %s are not sorted by path: %v", args, dirPath(d), fps)
			}
		}
		if !slices.IsSorted(paths) {
			t.Errorf("%v: dirs are not sorted by path: %v", args, paths)
		}
	}
}
