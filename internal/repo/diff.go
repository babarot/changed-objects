package repo

import (
	"fmt"
	"strings"
)

// Type is the kind of a change to a file.
type Type int

const (
	Added Type = iota + 1
	Modified
	Deleted
	Renamed
)

func (t Type) String() string {
	switch t {
	case Added:
		return "added"
	case Modified:
		return "modified"
	case Deleted:
		return "deleted"
	case Renamed:
		return "renamed"
	default:
		return "unknown"
	}
}

// ParseType returns the Type named s.
func ParseType(s string) (Type, error) {
	for _, t := range []Type{Added, Modified, Deleted, Renamed} {
		if t.String() == s {
			return t, nil
		}
	}
	return 0, fmt.Errorf("unknown type %q: want added, modified, deleted or renamed", s)
}

// MarshalText writes the type by its name, as in JSON.
func (t Type) MarshalText() ([]byte, error) { return []byte(t.String()), nil }

// Change is a change to one file. From is the old path of a renamed file.
type Change struct {
	Path string
	From string
	Type Type
}

// Diff returns the changes from rg.Base to rg.Head.
//
// It uses git diff-tree, which, unlike git diff, does not read the user's
// diff settings (diff.relative, diff.renames and the like), and overrides how
// submodules are ignored, so that the result is the same in every repository.
func (r *Repo) Diff(rg Range) ([]Change, error) {
	base := rg.Base
	if base == "" {
		empty, err := r.emptyTree()
		if err != nil {
			return nil, err
		}
		base = empty
	}
	out, err := r.git("diff-tree", "-r", "-z", "--name-status", "--find-renames", "--ignore-submodules=none", base, rg.Head)
	if err != nil {
		return nil, err
	}
	return parseNameStatus(out)
}

// emptyTree returns the object ID of the empty tree in the repository's hash
// algorithm.
func (r *Repo) emptyTree() (string, error) {
	out, err := r.gitInput([]byte{}, "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// parseNameStatus reads the output of git diff-tree -z --name-status: a
// status, then one path, or two for a rename or a copy, each ending in NUL.
func parseNameStatus(out string) ([]Change, error) {
	fields := strings.Split(out, "\x00")
	if n := len(fields); n > 0 && fields[n-1] == "" {
		fields = fields[:n-1]
	}
	var changes []Change
	next := func(i int) (string, error) {
		if i >= len(fields) {
			return "", fmt.Errorf("unexpected end of git diff-tree output")
		}
		return fields[i], nil
	}
	for i := 0; i < len(fields); {
		status := fields[i]
		if status == "" {
			return nil, fmt.Errorf("empty status in git diff-tree output")
		}
		switch status[0] {
		case 'A', 'M', 'T', 'D':
			path, err := next(i + 1)
			if err != nil {
				return nil, err
			}
			t := map[byte]Type{'A': Added, 'M': Modified, 'T': Modified, 'D': Deleted}[status[0]]
			changes = append(changes, Change{Path: path, Type: t})
			i += 2
		case 'R':
			from, err := next(i + 1)
			if err != nil {
				return nil, err
			}
			to, err := next(i + 2)
			if err != nil {
				return nil, err
			}
			changes = append(changes, Change{Path: to, From: from, Type: Renamed})
			i += 3
		default:
			return nil, fmt.Errorf("unexpected status %q in git diff-tree output", status)
		}
	}
	return changes, nil
}
