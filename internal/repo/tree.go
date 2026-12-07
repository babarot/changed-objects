package repo

import (
	"path"
	"strings"
)

// Tree is the list of files in one commit, by directory.
type Tree struct {
	// files holds, for each directory, the names of the files directly in it.
	// Every directory that holds a file somewhere below it has a key, even
	// with no files of its own. "." is the repository root.
	files map[string][]string
}

// Tree reads the files of commit rev. An empty rev is the empty tree.
func (r *Repo) Tree(rev string) (*Tree, error) {
	t := &Tree{files: map[string][]string{".": nil}}
	if rev == "" {
		return t, nil
	}
	out, err := r.git("ls-tree", "-r", "-z", "--full-tree", "--name-only", rev)
	if err != nil {
		return nil, err
	}
	for p := range strings.SplitSeq(out, "\x00") {
		if p != "" {
			t.add(p)
		}
	}
	return t, nil
}

// NewTree makes a tree from file paths, for tests that need one without a
// repository.
func NewTree(paths ...string) *Tree {
	t := &Tree{files: map[string][]string{".": nil}}
	for _, p := range paths {
		t.add(p)
	}
	return t
}

func (t *Tree) add(p string) {
	dir, name := path.Split(p)
	dir = strings.TrimSuffix(dir, "/")
	if dir == "" {
		dir = "."
	}
	t.files[dir] = append(t.files[dir], name)
	for d := dir; d != "."; {
		d = path.Dir(d)
		if _, ok := t.files[d]; ok {
			break
		}
		t.files[d] = nil
	}
}

// HasDir tells whether dir holds a file somewhere below it. The root "." is
// always there.
func (t *Tree) HasDir(dir string) bool {
	_, ok := t.files[dir]
	return ok
}

// Files returns the names of the files directly in dir.
func (t *Tree) Files(dir string) []string {
	return t.files[dir]
}
