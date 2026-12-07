package objects

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/babarot/changed-objects/internal/repo"
)

var rg = repo.Range{Base: "b111", Head: "h222"}

func added(p string) repo.Change    { return repo.Change{Path: p, Type: repo.Added} }
func modified(p string) repo.Change { return repo.Change{Path: p, Type: repo.Modified} }
func deleted(p string) repo.Change  { return repo.Change{Path: p, Type: repo.Deleted} }
func renamed(from, to string) repo.Change {
	return repo.Change{Path: to, From: from, Type: repo.Renamed}
}

// dirs summarizes the result's dirs as "path=status:file,file".
func dirs(r Result) []string {
	out := []string{}
	for _, d := range r.Dirs {
		var files []string
		for _, f := range d.Files {
			files = append(files, f.Path)
		}
		out = append(out, d.Path+"="+d.Status.String()+":"+strings.Join(files, ","))
	}
	return out
}

func files(r Result) []string {
	out := []string{}
	for _, f := range r.Files {
		out = append(out, f.Path)
	}
	return out
}

func build(t *testing.T, changes []repo.Change, base, head []string, o Options) Result {
	t.Helper()
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	return Build(rg, changes, repo.NewTree(base...), repo.NewTree(head...), o)
}

func TestRootMarker(t *testing.T) {
	marker := Options{RootMarkers: []string{"*.tf"}}
	tests := []struct {
		name       string
		base, head []string
		changes    []repo.Change
		opt        Options
		wantDirs   []string
		wantFiles  []string
	}{
		{
			name:     "a root deleted as a whole",
			base:     []string{"tf/dev/main.tf", "tf/dev/vars.tf", "tf/prod/main.tf"},
			head:     []string{"tf/prod/main.tf"},
			changes:  []repo.Change{deleted("tf/dev/main.tf"), deleted("tf/dev/vars.tf")},
			wantDirs: []string{"tf/dev=deleted:tf/dev/main.tf,tf/dev/vars.tf"},
		},
		{
			name:     "only a subdirectory of a root deleted",
			base:     []string{"tf/prod/main.tf", "tf/prod/files/x.json"},
			head:     []string{"tf/prod/main.tf"},
			changes:  []repo.Change{deleted("tf/prod/files/x.json")},
			wantDirs: []string{"tf/prod=modified:tf/prod/files/x.json"},
		},
		{
			name:     "only the marker deleted, the rest kept",
			base:     []string{"tf/main.tf", "tf/app/main.tf", "tf/app/config.json"},
			head:     []string{"tf/main.tf", "tf/app/config.json"},
			changes:  []repo.Change{deleted("tf/app/main.tf"), modified("tf/app/config.json")},
			wantDirs: []string{"tf=modified:tf/app/config.json", "tf/app=deleted:tf/app/main.tf"},
		},
		{
			name:     "the repository root is a root, and its markers are deleted",
			base:     []string{"main.tf", "README.md"},
			head:     []string{"README.md"},
			changes:  []repo.Change{deleted("main.tf")},
			wantDirs: []string{".=deleted:main.tf"},
		},
		{
			name:     "the repository root becomes a root",
			base:     []string{"README.md"},
			head:     []string{"README.md", "main.tf"},
			changes:  []repo.Change{added("main.tf")},
			wantDirs: []string{".=added:main.tf"},
		},
		{
			name:     "a new root",
			base:     []string{"tf/prod/main.tf"},
			head:     []string{"tf/prod/main.tf", "tf/stg/main.tf"},
			changes:  []repo.Change{added("tf/stg/main.tf")},
			wantDirs: []string{"tf/stg=added:tf/stg/main.tf"},
		},
		{
			name:     "a file moved from one root to another",
			base:     []string{"tf/a/main.tf", "tf/a/x.tf", "tf/b/main.tf"},
			head:     []string{"tf/a/main.tf", "tf/b/main.tf", "tf/b/x.tf"},
			changes:  []repo.Change{renamed("tf/a/x.tf", "tf/b/x.tf")},
			wantDirs: []string{"tf/a=modified:tf/a/x.tf", "tf/b=modified:tf/b/x.tf"},
		},
		{
			name:     "a root moved as a whole",
			base:     []string{"tf/old/main.tf"},
			head:     []string{"tf/new/main.tf"},
			changes:  []repo.Change{renamed("tf/old/main.tf", "tf/new/main.tf")},
			wantDirs: []string{"tf/new=added:tf/new/main.tf", "tf/old=deleted:tf/old/main.tf"},
		},
		{
			name:     "nested roots",
			base:     []string{"a/main.tf", "a/b/main.tf", "a/b/c/x.json"},
			head:     []string{"a/main.tf", "a/b/main.tf", "a/b/c/x.json"},
			changes:  []repo.Change{modified("a/b/c/x.json"), modified("a/main.tf")},
			wantDirs: []string{"a=modified:a/main.tf", "a/b=modified:a/b/c/x.json"},
		},
		{
			name:      "no marker anywhere",
			base:      []string{"docs/a.md"},
			head:      []string{"docs/a.md"},
			changes:   []repo.Change{modified("docs/a.md")},
			wantDirs:  []string{},
			wantFiles: []string{"docs/a.md"},
		},
		{
			name:     "a path argument with a file moved out of it",
			base:     []string{"terraform/main.tf", "terraform/a.tf", "k8s/main.tf"},
			head:     []string{"terraform/main.tf", "k8s/main.tf", "k8s/a.tf"},
			changes:  []repo.Change{renamed("terraform/a.tf", "k8s/a.tf")},
			opt:      Options{Paths: []string{"terraform"}},
			wantDirs: []string{"terraform=modified:terraform/a.tf"},
		},
		{
			name:     "an exclude on a directory above the path",
			base:     []string{"tf/a/main.tf", "tf/a/data_x/sub/b.json"},
			head:     []string{"tf/a/main.tf"},
			changes:  []repo.Change{deleted("tf/a/data_x/sub/b.json"), modified("tf/a/main.tf")},
			opt:      Options{Excludes: []string{"tf/**/data_*"}},
			wantDirs: []string{"tf/a=modified:tf/a/main.tf"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := tt.opt
			o.RootMarkers = marker.RootMarkers
			r := build(t, tt.changes, tt.base, tt.head, o)
			if got := dirs(r); !reflect.DeepEqual(got, tt.wantDirs) {
				t.Errorf("dirs = %q, want %q", got, tt.wantDirs)
			}
			if tt.wantFiles != nil {
				if got := files(r); !reflect.DeepEqual(got, tt.wantFiles) {
					t.Errorf("files = %q, want %q", got, tt.wantFiles)
				}
			}
		})
	}
}

func TestRenameSides(t *testing.T) {
	base := []string{"a/main.tf", "a/old.tf", "b/main.tf"}
	head := []string{"a/main.tf", "b/main.tf", "b/new.tf"}
	changes := []repo.Change{renamed("a/old.tf", "b/new.tf"), modified("a/main.tf")}
	tests := []struct {
		types     []repo.Type
		wantFiles []string
		wantDirs  []string
	}{
		{[]repo.Type{repo.Added, repo.Modified}, []string{"a/main.tf", "b/new.tf"}, []string{"a=modified:a/main.tf", "b=modified:b/new.tf"}},
		{[]repo.Type{repo.Deleted}, []string{"a/old.tf"}, []string{"a=modified:a/old.tf"}},
		{[]repo.Type{repo.Renamed}, []string{"a/old.tf", "b/new.tf"}, []string{"a=modified:a/old.tf", "b=modified:b/new.tf"}},
		{nil, []string{"a/main.tf", "a/old.tf", "b/new.tf"}, []string{"a=modified:a/main.tf,a/old.tf", "b=modified:b/new.tf"}},
	}
	for _, tt := range tests {
		r := build(t, changes, base, head, Options{RootMarkers: []string{"main.tf"}, Types: tt.types})
		if got := files(r); !reflect.DeepEqual(got, tt.wantFiles) {
			t.Errorf("types %v: files = %q, want %q", tt.types, got, tt.wantFiles)
		}
		if got := dirs(r); !reflect.DeepEqual(got, tt.wantDirs) {
			t.Errorf("types %v: dirs = %q, want %q", tt.types, got, tt.wantDirs)
		}
	}

	// The two sides carry each other's path
	r := build(t, changes[:1], base, head, Options{})
	want := []File{
		{Path: "a/old.tf", Type: repo.Renamed, To: "b/new.tf"},
		{Path: "b/new.tf", Type: repo.Renamed, From: "a/old.tf"},
	}
	if !reflect.DeepEqual(r.Files, want) {
		t.Errorf("files = %+v, want %+v", r.Files, want)
	}
}

func TestGroupBy(t *testing.T) {
	base := []string{"charts/a/Chart.yaml", "charts/b/Chart.yaml", "charts/README.md", "k8s/x/development/a.yaml", "k8s/x/overlays/production/b.yaml"}
	head := []string{"charts/a/Chart.yaml", "charts/a/templates/t.yaml", "charts/README.md", "k8s/x/development/a.yaml", "k8s/x/overlays/production/b.yaml"}
	changes := []repo.Change{
		added("charts/a/templates/t.yaml"),
		deleted("charts/b/Chart.yaml"),
		modified("charts/README.md"),
		modified("k8s/x/development/a.yaml"),
		modified("k8s/x/overlays/production/b.yaml"),
	}

	r := build(t, changes, base, head, Options{GroupBy: []string{"charts/*", "k8s/**/{development,production}"}})
	want := []string{
		"charts/a=modified:charts/a/templates/t.yaml",
		"charts/b=deleted:charts/b/Chart.yaml",
		"k8s/x/development=modified:k8s/x/development/a.yaml",
		"k8s/x/overlays/production=modified:k8s/x/overlays/production/b.yaml",
	}
	if got := dirs(r); !reflect.DeepEqual(got, want) {
		t.Errorf("dirs = %q, want %q", got, want)
	}
	if len(r.Files) != len(changes) {
		t.Errorf("files keeps every change: got %d", len(r.Files))
	}

	// Two nested directories match: the shallowest wins
	r = build(t, []repo.Change{modified("svc/a/svc/b/x.txt")}, []string{"svc/a/svc/b/x.txt"}, []string{"svc/a/svc/b/x.txt"}, Options{GroupBy: []string{"**/svc/*"}})
	if got, want := dirs(r), []string{"svc/a=modified:svc/a/svc/b/x.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("nested: dirs = %q, want %q", got, want)
	}

	// "*" would match the root too, which is not a candidate
	r = build(t, []repo.Change{modified("top.txt"), modified("a/b/c.txt")}, []string{"top.txt", "a/b/c.txt"}, []string{"top.txt", "a/b/c.txt"}, Options{GroupBy: []string{"*"}})
	if got, want := dirs(r), []string{"a=modified:a/b/c.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("dirs = %q, want %q", got, want)
	}
}

func TestNoGrouping(t *testing.T) {
	base := []string{"top.txt", "gone/a.txt", "keep/b.txt"}
	head := []string{"top.txt", "keep/b.txt", "new/c.txt"}
	changes := []repo.Change{modified("top.txt"), deleted("gone/a.txt"), modified("keep/b.txt"), added("new/c.txt")}
	r := build(t, changes, base, head, Options{})
	want := []string{".=modified:top.txt", "gone=deleted:gone/a.txt", "keep=modified:keep/b.txt", "new=added:new/c.txt"}
	if got := dirs(r); !reflect.DeepEqual(got, want) {
		t.Errorf("dirs = %q, want %q", got, want)
	}
}

func TestStatusFiltersDirsOnly(t *testing.T) {
	base := []string{"gone/a.txt", "keep/b.txt"}
	head := []string{"keep/b.txt"}
	changes := []repo.Change{deleted("gone/a.txt"), modified("keep/b.txt")}
	r := build(t, changes, base, head, Options{Statuses: []Status{DirAdded, DirModified}})
	if got, want := dirs(r), []string{"keep=modified:keep/b.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("dirs = %q, want %q", got, want)
	}
	if got, want := files(r), []string{"gone/a.txt", "keep/b.txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("files = %q, want %q", got, want)
	}
}

func TestPaths(t *testing.T) {
	tree := []string{"terraform/a/main.tf", "terraform/b/prod/main.tf", "terraformx/c.tf", "k8s/d.yaml"}
	changes := []repo.Change{modified("terraform/a/main.tf"), modified("terraform/b/prod/main.tf"), modified("terraformx/c.tf"), modified("k8s/d.yaml")}
	tests := []struct {
		paths []string
		want  []string
	}{
		{[]string{"terraform"}, []string{"terraform/a/main.tf", "terraform/b/prod/main.tf"}},
		{[]string{"./terraform/"}, []string{"terraform/a/main.tf", "terraform/b/prod/main.tf"}},
		{[]string{"terraform/*/prod"}, []string{"terraform/b/prod/main.tf"}},
		{[]string{"**/*.yaml"}, []string{"k8s/d.yaml"}},
		{[]string{"k8s", "terraformx"}, []string{"k8s/d.yaml", "terraformx/c.tf"}},
		{[]string{"."}, []string{"k8s/d.yaml", "terraform/a/main.tf", "terraform/b/prod/main.tf", "terraformx/c.tf"}},
	}
	for _, tt := range tests {
		r := build(t, changes, tree, tree, Options{Paths: tt.paths})
		if got := files(r); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("paths %q: files = %q, want %q", tt.paths, got, tt.want)
		}
	}
}

func TestExclude(t *testing.T) {
	tree := []string{"tf/modules/m/main.tf", "tf/a/README.md", "tf/a/main.tf"}
	changes := []repo.Change{modified("tf/modules/m/main.tf"), modified("tf/a/README.md"), modified("tf/a/main.tf")}
	r := build(t, changes, tree, tree, Options{Excludes: []string{"tf/modules/**", "**/*.md"}})
	if got, want := files(r), []string{"tf/a/main.tf"}; !reflect.DeepEqual(got, want) {
		t.Errorf("files = %q, want %q", got, want)
	}
	// A pattern on a directory, without **
	r = build(t, changes, tree, tree, Options{Excludes: []string{"tf/modules"}})
	if got, want := files(r), []string{"tf/a/README.md", "tf/a/main.tf"}; !reflect.DeepEqual(got, want) {
		t.Errorf("files = %q, want %q", got, want)
	}
}

func TestValidate(t *testing.T) {
	for _, o := range []Options{
		{GroupBy: []string{"a/*"}, RootMarkers: []string{"*.tf"}},
		{Excludes: []string{"["}},
		{Paths: []string{"a/{b"}},
		{GroupBy: []string{"["}},
		{RootMarkers: []string{"["}},
	} {
		if err := o.Validate(); err == nil {
			t.Errorf("Validate(%+v): want an error", o)
		}
	}
}

func TestParseStatus(t *testing.T) {
	for _, s := range []Status{DirAdded, DirModified, DirDeleted} {
		got, err := ParseStatus(s.String())
		if err != nil || got != s {
			t.Errorf("ParseStatus(%q) = %v, %v", s, got, err)
		}
	}
	if _, err := ParseStatus("renamed"); err == nil {
		t.Error("ParseStatus(renamed): want an error")
	}
}

func TestJSON(t *testing.T) {
	base := []string{"tf/prod/main.tf", "tf/prod/old.tf"}
	head := []string{"tf/prod/main.tf", "tf/stg/main.tf", "tf/stg/new.tf"}
	changes := []repo.Change{modified("tf/prod/main.tf"), added("tf/stg/main.tf"), renamed("tf/prod/old.tf", "tf/stg/new.tf")}
	r := build(t, changes, base, head, Options{RootMarkers: []string{"main.tf"}})
	got, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"base":"b111","head":"h222",` +
		`"files":[{"path":"tf/prod/main.tf","type":"modified"},{"path":"tf/prod/old.tf","type":"renamed","to":"tf/stg/new.tf"},{"path":"tf/stg/main.tf","type":"added"},{"path":"tf/stg/new.tf","type":"renamed","from":"tf/prod/old.tf"}],` +
		`"dirs":[{"path":"tf/prod","status":"modified","files":[{"path":"tf/prod/main.tf","type":"modified"},{"path":"tf/prod/old.tf","type":"renamed","to":"tf/stg/new.tf"}]},` +
		`{"path":"tf/stg","status":"added","files":[{"path":"tf/stg/main.tf","type":"added"},{"path":"tf/stg/new.tf","type":"renamed","from":"tf/prod/old.tf"}]}]}`
	if string(got) != want {
		t.Errorf("json =\n%s\nwant\n%s", got, want)
	}

	// No changes, and the empty tree as the base
	empty := Build(repo.Range{Head: "h222"}, nil, repo.NewTree(), repo.NewTree(), Options{})
	got, err = json.Marshal(empty)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"base":null,"head":"h222","files":[],"dirs":[]}`; string(got) != want {
		t.Errorf("json = %s, want %s", got, want)
	}
}
