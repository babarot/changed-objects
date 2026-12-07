// Package objects turns the changes between two commits into the files and
// the directories a CI job acts on: it filters the changed paths, groups them
// into directories, and tells whether each directory was added, modified or
// deleted, judging only from the trees of the two commits.
package objects

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/babarot/changed-objects/internal/repo"
)

// Tree is the list of files of one commit, by directory.
type Tree interface {
	// HasDir tells whether dir holds a file somewhere below it. The root "."
	// is always there.
	HasDir(dir string) bool
	// Files returns the names of the files directly in dir.
	Files(dir string) []string
}

// Status is what happened to a directory between the two commits.
type Status int

const (
	DirAdded Status = iota + 1
	DirModified
	DirDeleted
)

func (s Status) String() string {
	switch s {
	case DirAdded:
		return "added"
	case DirModified:
		return "modified"
	case DirDeleted:
		return "deleted"
	default:
		return "unknown"
	}
}

// MarshalText writes the status by its name, as in JSON.
func (s Status) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// ParseStatus returns the Status named s.
func ParseStatus(s string) (Status, error) {
	for _, st := range []Status{DirAdded, DirModified, DirDeleted} {
		if st.String() == s {
			return st, nil
		}
	}
	return 0, fmt.Errorf("unknown status %q: want added, modified or deleted", s)
}

// Options says which paths to keep and how to group them.
type Options struct {
	// Paths keeps the paths that match any of these patterns, or that are
	// below a directory that does. Empty keeps every path.
	Paths []string
	// Excludes drops the paths that match any of these patterns, or whose
	// directory, or any directory above it, does.
	Excludes []string
	// Types keeps the paths whose side is one of these types. Empty keeps
	// every path. The new path of a rename is on the added and the renamed
	// side, and the old path on the deleted and the renamed side.
	Types []repo.Type
	// GroupBy groups each path into the shallowest directory above it that
	// matches any of these patterns.
	GroupBy []string
	// RootMarkers groups each path into the nearest directory above it,
	// the root included, that directly holds a file whose name matches any
	// of these patterns.
	RootMarkers []string
	// Statuses keeps the directories with one of these statuses. Empty
	// keeps every directory.
	Statuses []Status
}

// Validate checks the patterns and the combination of options, and cleans
// up Paths.
func (o *Options) Validate() error {
	if len(o.GroupBy) > 0 && len(o.RootMarkers) > 0 {
		return errors.New("--group-by and --root-marker cannot be used together")
	}
	for i, p := range o.Paths {
		p = strings.TrimPrefix(p, "./")
		p = strings.TrimSuffix(p, "/")
		if p == "" {
			p = "."
		}
		o.Paths[i] = p
	}
	for _, set := range []struct {
		name     string
		patterns []string
	}{{"path", o.Paths}, {"--exclude", o.Excludes}, {"--group-by", o.GroupBy}, {"--root-marker", o.RootMarkers}} {
		for _, p := range set.patterns {
			if !doublestar.ValidatePattern(p) {
				return fmt.Errorf("invalid %s pattern %q", set.name, p)
			}
		}
	}
	return nil
}

// File is one changed path. For a rename, the old path has To and the new
// path has From.
type File struct {
	Path string    `json:"path"`
	Type repo.Type `json:"type"`
	From string    `json:"from,omitempty"`
	To   string    `json:"to,omitempty"`
}

// Dir is a directory the changed paths were grouped into.
type Dir struct {
	Path   string `json:"path"`
	Status Status `json:"status"`
	Files  []File `json:"files"`
}

// Result is the output of the command.
type Result struct {
	// Base is the commit compared with, or nil for the empty tree.
	Base  *string `json:"base"`
	Head  string  `json:"head"`
	Files []File  `json:"files"`
	Dirs  []Dir   `json:"dirs"`
}

// touched is one path a change touches, with the types it stands for.
type touched struct {
	file  File
	sides []repo.Type
	// inBase tells whether the path is in the base commit only, so that
	// its directory is looked up in the base tree.
	inBase bool
}

// touchedPaths splits a change into the paths it touches.
func touchedPaths(c repo.Change) []touched {
	switch c.Type {
	case repo.Renamed:
		return []touched{
			{file: File{Path: c.From, Type: repo.Renamed, To: c.Path}, sides: []repo.Type{repo.Deleted, repo.Renamed}, inBase: true},
			{file: File{Path: c.Path, Type: repo.Renamed, From: c.From}, sides: []repo.Type{repo.Added, repo.Renamed}},
		}
	case repo.Deleted:
		return []touched{{file: File{Path: c.Path, Type: c.Type}, sides: []repo.Type{repo.Deleted}, inBase: true}}
	default:
		return []touched{{file: File{Path: c.Path, Type: c.Type}, sides: []repo.Type{c.Type}}}
	}
}

// Build filters the changes, groups the paths that are left into
// directories, and decides each directory's status from the two trees. o
// must have passed Validate.
func Build(rg repo.Range, changes []repo.Change, base, head Tree, o Options) Result {
	res := Result{Head: rg.Head, Files: []File{}, Dirs: []Dir{}}
	if rg.Base != "" {
		b := rg.Base
		res.Base = &b
	}

	dirs := map[string][]File{}
	for _, c := range changes {
		for _, t := range touchedPaths(c) {
			if !o.keep(t) {
				continue
			}
			res.Files = append(res.Files, t.file)
			tree := head
			if t.inBase {
				tree = base
			}
			if dir, ok := o.group(t.file.Path, tree); ok {
				dirs[dir] = append(dirs[dir], t.file)
			}
		}
	}

	for dir, files := range dirs {
		st := o.status(dir, base, head)
		if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, st) {
			continue
		}
		sortFiles(files)
		res.Dirs = append(res.Dirs, Dir{Path: dir, Status: st, Files: files})
	}
	sortFiles(res.Files)
	slices.SortFunc(res.Dirs, func(a, b Dir) int { return strings.Compare(a.Path, b.Path) })
	return res
}

func sortFiles(files []File) {
	slices.SortStableFunc(files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
}

// keep tells whether a touched path passes the path, exclude and type
// filters.
func (o Options) keep(t touched) bool {
	p := t.file.Path
	if len(o.Paths) > 0 && !slices.ContainsFunc(o.Paths, func(pat string) bool { return underPattern(pat, p) }) {
		return false
	}
	if slices.ContainsFunc(o.Excludes, func(pat string) bool { return excluded(pat, p) }) {
		return false
	}
	if len(o.Types) > 0 && !slices.ContainsFunc(t.sides, func(s repo.Type) bool { return slices.Contains(o.Types, s) }) {
		return false
	}
	return true
}

// underPattern tells whether p matches pat, or is below a directory that
// does. "." matches every path.
func underPattern(pat, p string) bool {
	if pat == "." {
		return true
	}
	return doublestar.MatchUnvalidated(pat, p) || doublestar.MatchUnvalidated(pat+"/**", p)
}

// excluded tells whether p, or any directory above it, matches pat.
func excluded(pat, p string) bool {
	if doublestar.MatchUnvalidated(pat, p) {
		return true
	}
	for d := path.Dir(p); d != "."; d = path.Dir(d) {
		if doublestar.MatchUnvalidated(pat, d) {
			return true
		}
	}
	return false
}

// group returns the directory p goes into, looking up root markers in tree,
// or false when p goes into none.
func (o Options) group(p string, tree Tree) (string, bool) {
	dir := path.Dir(p)
	switch {
	case len(o.GroupBy) > 0:
		// The shallowest matching directory. The root is not a candidate,
		// since a pattern such as "*" would then put everything into it
		for _, d := range ancestors(dir) {
			if slices.ContainsFunc(o.GroupBy, func(pat string) bool { return doublestar.MatchUnvalidated(pat, d) }) {
				return d, true
			}
		}
		return "", false
	case len(o.RootMarkers) > 0:
		for d := dir; ; d = path.Dir(d) {
			if o.hasMarker(tree, d) {
				return d, true
			}
			if d == "." {
				return "", false
			}
		}
	default:
		return dir, true
	}
}

// ancestors returns the directories from the shallowest down to dir,
// without the root.
func ancestors(dir string) []string {
	if dir == "." {
		return nil
	}
	parts := strings.Split(dir, "/")
	out := make([]string, len(parts))
	for i := range parts {
		out[i] = strings.Join(parts[:i+1], "/")
	}
	return out
}

func (o Options) hasMarker(tree Tree, dir string) bool {
	return slices.ContainsFunc(tree.Files(dir), func(name string) bool {
		return slices.ContainsFunc(o.RootMarkers, func(pat string) bool { return doublestar.MatchUnvalidated(pat, name) })
	})
}

// status decides what happened to dir: with root markers, whether it is a
// root in each tree; otherwise, whether it exists in each tree.
func (o Options) status(dir string, base, head Tree) Status {
	inBase, inHead := base.HasDir(dir), head.HasDir(dir)
	if len(o.RootMarkers) > 0 {
		inBase, inHead = o.hasMarker(base, dir), o.hasMarker(head, dir)
	}
	switch {
	case inBase && inHead:
		return DirModified
	case inHead:
		return DirAdded
	case inBase:
		return DirDeleted
	default:
		// A path is grouped into a directory of the tree it is in, so this
		// does not happen; call it modified rather than drop the directory
		return DirModified
	}
}
