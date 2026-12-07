package detect

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/k0kubun/pp/v3"
	"github.com/samber/lo"

	"github.com/babarot/changed-objects/internal/git"
)

type client struct {
	args    []string
	opt     Option
	changes []git.Change
	pp      *pp.PrettyPrinter
}

type Option struct {
	DefaultBranch string
	MergeBase     string
	Types         []string
	Ignores       []string
	GroupBy       []string
	DirExist      string
	RootMarker    string
}

// Validate reports the first invalid glob pattern among the options, naming
// the flag it came from.
func (o Option) Validate() error {
	for _, f := range []struct {
		flag     string
		patterns []string
	}{
		{"--ignore", o.Ignores},
		{"--group-by", o.GroupBy},
		{"--root-marker", lo.Compact([]string{o.RootMarker})},
	} {
		for _, p := range f.patterns {
			if !doublestar.ValidatePattern(p) {
				return fmt.Errorf("invalid %s pattern %q", f.flag, p)
			}
		}
	}
	return nil
}

// underDir reports whether the change is in dir or below it, comparing whole
// path components. dir must be cleaned; "." matches everything.
func underDir(change git.Change, dir string) bool {
	if dir == "." {
		return true
	}
	parent := filepath.Dir(change.Path)
	return parent == dir || strings.HasPrefix(parent, dir+"/")
}

func New(path string, args []string, opt Option) (client, error) {
	if err := opt.Validate(); err != nil {
		return client{}, err
	}
	changes, err := git.Open(git.Config{
		Path:          path,
		DefaultBranch: opt.DefaultBranch,
		MergeBase:     opt.MergeBase,
	})
	if err != nil {
		return client{}, err
	}

	printer := pp.New()
	printer.SetColoringEnabled(false)
	printer.SetExportedOnly(true)
	return client{
		args:    args,
		opt:     opt,
		changes: changes,
		pp:      printer,
	}, nil
}

func (c client) Run() (Diff, error) {
	changes := c.changes

	if len(c.args) > 0 {
		// keep changes under any of the given dirs
		dirs := lo.Map(c.args, func(arg string, _ int) string {
			return filepath.ToSlash(filepath.Clean(arg))
		})
		changes = lo.Filter(changes, func(change git.Change, _ int) bool {
			return lo.SomeBy(dirs, func(dir string) bool {
				return underDir(change, dir)
			})
		})
	}

	for _, ignore := range c.opt.Ignores {
		// filter out by given patterns, matched against the parent dir and the file path
		changes = lo.Filter(changes, func(change git.Change, _ int) bool {
			for _, target := range []string{filepath.Dir(change.Path), change.Path} {
				if match, err := doublestar.Match(ignore, target); err != nil || match {
					return false
				}
			}
			return true
		})
	}

	if len(c.opt.Types) > 0 {
		// filter by change type, keeping the original order
		changes = lo.Filter(changes, func(change git.Change, _ int) bool {
			for _, ty := range c.opt.Types {
				switch {
				case ty == "added" && change.Type == git.Addition,
					ty == "deleted" && change.Type == git.Deletion,
					ty == "modified" && change.Type == git.Modification:
					return true
				}
			}
			return false
		})
	}

	// filter by the existence of parent dir
	changes = lo.Filter(changes, func(change git.Change, _ int) bool {
		_, err := os.Stat(filepath.Dir(change.Path))
		exist := err == nil
		switch c.opt.DirExist {
		case "true":
			return exist
		case "false":
			return !exist
		default:
			return true
		}
	})

	files := c.getFiles(changes)
	dirs := c.getDirs(changes)

	if files == nil {
		files = []File{}
	}
	if dirs == nil {
		dirs = []Dir{}
	}

	return Diff{
		Files: files,
		Dirs:  dirs,
	}, nil
}

func (c client) getFiles(changes []git.Change) []File {
	var files []File

	for _, change := range changes {
		files = append(files, getFile(change))
	}
	return files
}

func (c client) getDirs(changes []git.Change) []Dir {
	matrix := make(map[string]Dir)
	for path, changes := range findDirWithPatterns(changes, c.opt.GroupBy) {
		resolvedPath := path
		if c.opt.RootMarker != "" {
			root := findRootByMarker(path, c.opt.RootMarker)
			if root == "" {
				log.Printf("[DEBUG] getDirs: skipping %q: no root marker %q found in ancestors", path, c.opt.RootMarker)
				continue
			}
			log.Printf("[DEBUG] getDirs: resolved %q -> %q by root-marker", path, root)
			resolvedPath = root
		}
		for _, change := range changes {
			dir, ok := matrix[resolvedPath]
			if ok {
				log.Printf("[TRACE] getDirs: updated %q", resolvedPath)
				dir.Files = append(dir.Files, getFile(change))
			} else {
				log.Printf("[TRACE] getDirs: created %q", resolvedPath)
				dir = Dir{
					Path: resolvedPath,
					Exist: func() bool {
						_, err := os.Stat(resolvedPath)
						return err == nil
					}(),
					Files: []File{getFile(change)},
				}
			}
			matrix[resolvedPath] = dir
		}
	}

	// Map iteration order is random, so sort to keep the output stable.
	var dirs []Dir
	for _, dir := range matrix {
		slices.SortStableFunc(dir.Files, func(a, b File) int {
			return strings.Compare(a.Path, b.Path)
		})
		dirs = append(dirs, dir)
	}
	slices.SortFunc(dirs, func(a, b Dir) int {
		return strings.Compare(a.Path, b.Path)
	})
	return dirs
}

func getSteps(path string) []string {
	var steps []string
	step := path
	for {
		steps = append(steps, step)
		step = filepath.Dir(step)
		if step == "." || step == "/" {
			break
		}
	}
	return steps
}

func findRootByMarker(dir string, marker string) string {
	steps := getSteps(dir)
	// getSteps stops before the repository root (".") because --group-by must
	// not see it, but a marker at the root is a valid root.
	if !filepath.IsAbs(dir) && steps[len(steps)-1] != "." {
		steps = append(steps, ".")
	}
	for _, step := range steps {
		entries, err := os.ReadDir(step)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			matched, err := doublestar.Match(marker, entry.Name())
			if err != nil {
				continue
			}
			if matched {
				return step
			}
		}
	}
	return ""
}

func findDirWithPatterns(changes []git.Change, patterns []string) map[string][]git.Change {
	found := make(map[string][]git.Change)

	if len(patterns) == 0 {
		// If no patterns are specified, use the direct parent directory of each file
		for _, change := range changes {
			parentDir := filepath.Dir(change.Path)
			found[parentDir] = append(found[parentDir], change)
		}
		return found
	}

	// If patterns are specified, use the minimum match
	min := true

	for _, change := range changes {
		steps := getSteps(filepath.Dir(change.Path))
		var dirs []string
		for _, pattern := range patterns {
			dirs = append(dirs, lo.FilterMap(steps, func(step string, _ int) (string, bool) {
				matched, _ := doublestar.Match(pattern, step)
				return step, matched
			})...)
		}
		if len(dirs) == 0 {
			continue
		}
		var dir string
		if min {
			dir = lo.MinBy(dirs, func(item string, dir string) bool {
				return len(strings.Split(item, "/")) < len(strings.Split(dir, "/"))
			})
		} else {
			dir = lo.MaxBy(dirs, func(item string, dir string) bool {
				return len(strings.Split(item, "/")) > len(strings.Split(dir, "/"))
			})
		}
		found[dir] = append(found[dir], change)
	}

	return found
}
