package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/babarot/changed-objects/internal/gittest"
)

// These tests run the CLI end to end on real git repositories: flags in, JSON
// out. The JSON is what CI jobs build their matrices from, so golden files
// pin it. Rewrite them with: go test -run TestCLIGolden -update

var update = flag.Bool("update", false, "rewrite the golden files in testdata/golden")

// scenario is a feature branch cut from main, after which main moved on.
//
// On main, before the branch:
//
//	terraform/envs/{dev,prod,stg}/  roots, each with main.tf
//	terraform/envs/prod/files/      a subdirectory of the prod root
//	terraform/modules/vpc/          a module, not a root to deploy
//	app/, docs/, legacy/            plain directories
//
// The feature branch:
//
//   - deletes terraform/envs/dev as a whole
//   - deletes terraform/envs/prod/files, and modifies prod/main.tf
//   - adds the root terraform/envs/qa
//   - renames stg/main.tf to stg/stg.tf, and moves app/util.go to lib/util.go
//   - modifies the vpc module, app/main.go and docs/guide.md, adds docs/new.md
//   - deletes legacy/
//
// main then adds the root terraform/envs/sandbox, which the branch never saw.
type scenario struct {
	*gittest.Repo
	base string // where the branch was cut
	head string
}

func newScenario(t *testing.T) scenario {
	t.Helper()
	r := gittest.New(t)
	r.Write(map[string]string{
		"README.md":                        "readme\n",
		"docs/guide.md":                    "guide\n",
		"app/main.go":                      "package main\n",
		"app/util.go":                      strings.Repeat("// util\n", 10),
		"legacy/old.sh":                    "echo old\n",
		"terraform/modules/vpc/main.tf":    "# vpc\n",
		"terraform/envs/dev/main.tf":       "# dev\n",
		"terraform/envs/dev/vars.tf":       "# dev vars\n",
		"terraform/envs/prod/main.tf":      "# prod\n",
		"terraform/envs/prod/files/a.json": "{}\n",
		"terraform/envs/stg/main.tf":       strings.Repeat("# stg\n", 10),
		"terraform/envs/stg/README.md":     "stg\n",
	})
	base := r.Commit("initial")
	r.Push()

	r.Git("switch", "--quiet", "-c", "feature")
	r.Git("rm", "--quiet", "-r", "terraform/envs/dev", "terraform/envs/prod/files", "legacy")
	r.Git("mv", "terraform/envs/stg/main.tf", "terraform/envs/stg/stg.tf")
	r.Write(map[string]string{
		"terraform/envs/prod/main.tf":   "# prod changed\n",
		"terraform/envs/qa/main.tf":     "# qa\n",
		"terraform/modules/vpc/main.tf": "# vpc changed\n",
		"app/main.go":                   "package main // changed\n",
		"docs/guide.md":                 "guide changed\n",
		"docs/new.md":                   "new\n",
		"lib/util.go":                   strings.Repeat("// util\n", 10),
	})
	r.Remove("app/util.go")
	head := r.Commit("change")

	r.Git("switch", "--quiet", "main")
	r.Write(map[string]string{"terraform/envs/sandbox/main.tf": "# sandbox\n"})
	r.Commit("add sandbox on main")
	r.Push()
	r.Git("switch", "--quiet", "feature")
	return scenario{Repo: r, base: base, head: head}
}

// runCLI runs the CLI with dir as the current directory, and returns its
// standard output and standard error. t.Chdir rules out t.Parallel, so these
// tests run one after another.
func runCLI(t *testing.T, dir string, args ...string) (string, string, error) {
	t.Helper()
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	err := run(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

// normalize checks that the output compares the scenario's two commits, and
// replaces their IDs, which change on every run, with fixed names.
func normalize(t *testing.T, s scenario, out string) string {
	t.Helper()
	var v struct {
		Base *string `json:"base"`
		Head string  `json:"head"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if v.Base == nil || *v.Base != s.base || v.Head != s.head {
		t.Fatalf("compared %v..%s, want %s..%s", v.Base, v.Head, s.base, s.head)
	}
	out = strings.ReplaceAll(out, s.base, "BASE")
	return strings.ReplaceAll(out, s.head, "HEAD")
}

// indent pretty-prints JSON, so that the golden files read well in a diff.
func indent(t *testing.T, out string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(out), "", "  "); err != nil {
		t.Fatal(err)
	}
	return buf.String() + "\n"
}

func TestCLIGolden(t *testing.T) {
	// runCLI changes the current directory, so find the golden files first
	goldenDir, err := filepath.Abs(filepath.Join("testdata", "golden"))
	if err != nil {
		t.Fatal(err)
	}
	s := newScenario(t)
	tf := []string{"--root-marker", "*.tf", "--exclude", "terraform/modules/**", "terraform"}
	cases := []struct {
		name string
		args []string
	}{
		{"no_flags", nil},
		{"root_marker", tf},
		{"root_marker_deleted", append([]string{"--status", "deleted"}, tf...)},
		{"root_marker_existing", append([]string{"--status", "added,modified"}, tf...)},
		{"group_by", []string{"--group-by", "terraform/envs/*"}},
		{"type_added_modified", []string{"--type", "added", "--type", "modified"}},
		{"type_deleted", []string{"--type", "deleted"}},
		{"exclude", []string{"--exclude", "**/*.md", "--exclude", "terraform"}},
		{"paths", []string{"app", "lib"}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			out, _, err := runCLI(t, s.Dir, tt.args...)
			if err != nil {
				t.Fatal(err)
			}
			got := indent(t, normalize(t, s, out))
			golden := filepath.Join(goldenDir, tt.name+".json")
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
				t.Fatalf("%v (rewrite the golden files with -update)", err)
			}
			if got != string(want) {
				t.Errorf("output differs from %s:\n%s", golden, got)
			}
		})
	}
}

// dirsByStatus returns "path=status" for each dir of the output.
func dirsByStatus(t *testing.T, out string) []string {
	t.Helper()
	var v struct {
		Dirs []struct {
			Path   string `json:"path"`
			Status string `json:"status"`
		} `json:"dirs"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	got := []string{}
	for _, d := range v.Dirs {
		got = append(got, d.Path+"="+d.Status)
	}
	return got
}

func TestCLIDeletedRoots(t *testing.T) {
	// A root deleted as a whole comes out as deleted, a root that only lost a
	// subdirectory as modified, and a root added on main after the branch was
	// cut does not come out at all
	s := newScenario(t)
	out, _, err := runCLI(t, s.Dir, "--root-marker", "*.tf", "--exclude", "terraform/modules/**", "terraform")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"terraform/envs/dev=deleted", "terraform/envs/prod=modified", "terraform/envs/qa=added", "terraform/envs/stg=modified"}
	if got := dirsByStatus(t, out); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("dirs = %q, want %q", got, want)
	}
}

func TestCLIFromSubdirectory(t *testing.T) {
	s := newScenario(t)
	args := []string{"--root-marker", "*.tf", "terraform"}
	want, _, err := runCLI(t, s.Dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(s.Dir, "terraform", "envs")
	got, _, err := runCLI(t, sub, args...)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("from a subdirectory:\n%s\nwant\n%s", got, want)
	}
	got, _, err = runCLI(t, t.TempDir(), append([]string{"-C", sub}, args...)...)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("with -C:\n%s\nwant\n%s", got, want)
	}
}

func TestCLIBase(t *testing.T) {
	s := newScenario(t)
	// --base origin/main compares with main as it is now, so the sandbox
	// root that main added shows up as deleted
	out, _, err := runCLI(t, s.Dir, "--base", "origin/main", "--root-marker", "*.tf", "--status", "deleted", "terraform/envs")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"terraform/envs/dev=deleted", "terraform/envs/sandbox=deleted"}
	if got := dirsByStatus(t, out); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("--base: dirs = %q, want %q", got, want)
	}
	// With --merge-base it does not
	out, _, err = runCLI(t, s.Dir, "--base", "origin/main", "--merge-base", "--root-marker", "*.tf", "--status", "deleted", "terraform/envs")
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"terraform/envs/dev=deleted"}
	if got := dirsByStatus(t, out); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("--base --merge-base: dirs = %q, want %q", got, want)
	}
}

func TestCLIOnMain(t *testing.T) {
	// On main, HEAD is compared with its parent: only what main added
	s := newScenario(t)
	s.Git("switch", "--quiet", "main")
	out, _, err := runCLI(t, s.Dir, "--root-marker", "*.tf")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"terraform/envs/sandbox=added"}
	if got := dirsByStatus(t, out); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("dirs = %q, want %q", got, want)
	}
}

func TestCLIEmpty(t *testing.T) {
	s := newScenario(t)
	out, _, err := runCLI(t, s.Dir, "--base", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out, `"files":[],"dirs":[]}`+"\n") {
		t.Errorf("output = %s", out)
	}
}

func TestCLIHelpAndVersion(t *testing.T) {
	dir := t.TempDir()
	out, _, err := runCLI(t, dir, "--help")
	if err != nil {
		t.Fatalf("--help: %v", err)
	}
	for _, s := range []string{"[OPTIONS] [PATH...]", "--base=REV", "--merge-base", "--root-marker=PATTERN", "-C=DIR"} {
		if !strings.Contains(out, s) {
			t.Errorf("--help does not mention %q:\n%s", s, out)
		}
	}
	out, _, err = runCLI(t, dir, "--version")
	if err != nil || !strings.HasPrefix(out, Version) {
		t.Errorf("--version = %q, %v", out, err)
	}
}

func TestCLIErrors(t *testing.T) {
	s := newScenario(t)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--group-by", "a/*", "--root-marker", "*.tf"}, "cannot be used together"},
		{[]string{"--type", "added,copied"}, `--type: unknown type "copied"`},
		{[]string{"--status", "renamed"}, `--status: unknown status "renamed"`},
		{[]string{"--exclude", "["}, `invalid --exclude pattern "["`},
		{[]string{"--base-branch", "nope"}, "refs/remotes/origin/nope does not exist"},
		{[]string{"--base", "nope"}, `"nope" does not resolve to a commit`},
		{[]string{"--merge-base=origin/main"}, "merge-base"},
		// v0.3 took a value; written with a space, the value would be a path
		{[]string{"--merge-base", "origin/main"}, "--merge-base needs --base"},
		{[]string{"--merge-base"}, "--merge-base needs --base"},
		{[]string{"--dir-exist", "true"}, "unknown flag"},
	}
	for _, tt := range cases {
		_, _, err := runCLI(t, s.Dir, tt.args...)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%q: error = %v, want it to contain %q", tt.args, err, tt.want)
		}
	}
	if _, _, err := runCLI(t, t.TempDir()); err == nil || !strings.Contains(err.Error(), "not in a git repository") {
		t.Errorf("outside a repository: error = %v", err)
	}
}

func TestCLIDebug(t *testing.T) {
	s := newScenario(t)
	_, stderr, err := runCLI(t, s.Dir, "--debug")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"comparing with the merge base", "git", "diff-tree"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("--debug output does not contain %q:\n%s", want, stderr)
		}
	}
	_, stderr, err = runCLI(t, s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "" {
		t.Errorf("without --debug, standard error = %q", stderr)
	}
}
