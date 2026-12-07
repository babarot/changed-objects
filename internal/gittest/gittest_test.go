package gittest

import "testing"

func TestRepo(t *testing.T) {
	r := New(t)
	r.Write(map[string]string{"a/b.txt": "1"})
	first := r.Commit("first")
	r.Push()
	if got := r.Git("rev-parse", "origin/main"); got != first {
		t.Fatalf("origin/main = %s, want %s", got, first)
	}
	r.Remove("a/b.txt")
	r.Commit("second")
	if got := r.Git("diff", "--name-status", "origin/main", "HEAD"); got != "D\ta/b.txt" {
		t.Fatalf("diff = %q", got)
	}
}
