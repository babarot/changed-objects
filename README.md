changed-objects
===============

Get changed objects within the commit histories by comparing between two points.

```console
Usage:
  changed-objects [OPTIONS]

Application Options:
  -v, --version                       Show version
  -b, --default-branch=               Specify default branch name (default:
                                      main)
  -m, --merge-base=                   Specify a Git reference as good common
                                      ancestors as possible for a merge
      --type=[added|modified|deleted] Specify the type of changed objects
      --ignore=                       Specify a pattern to skip when showing
                                      changed objects
      --group-by=                     Specify a pattern to make into one group
                                      when showing changed objects
      --dir-exist=[true|false|all]    Filter objects by state of dir existing
                                      (default: all)
      --root-marker=                  Specify a glob pattern of file that marks
                                      the root directory (e.g. *.tf)

Help Options:
  -h, --help                          Show this help message
```

## Usage

```console
$ changed-objects
{"files":[{"name":"ditto.go","path":"ditto/ditto.go","type":"deleted","parent_dir":{"path":"ditto","exist":false}},{"name":"go.mod","path":"go.mod","type":"modified","parent_dir":{"path":".","exist":true}},{"name":"go.sum","path":"go.sum","type":"modified","parent_dir":{"path":".","exist":true}},{"name":"detect.go","path":"internal/detect/detect.go","type":"added","parent_dir":{"path":"internal/detect","exist":true}},{"name":"file.go","path":"internal/detect/file.go","type":"added","parent_dir":{"path":"internal/detect","exist":true}},{"name":"git.go","path":"internal/git/git.go","type":"added","parent_dir":{"path":"internal/git","exist":true}},{"name":"main.go","path":"main.go","type":"modified","parent_dir":{"path":".","exist":true}}],"dirs":[{"path":"ditto","exist":false,"files":[{"name":"ditto.go","path":"ditto/ditto.go","type":"deleted","parent_dir":{"path":"ditto","exist":false}}]},{"path":".","exist":true,"files":[{"name":"go.mod","path":"go.mod","type":"modified","parent_dir":{"path":".","exist":true}},{"name":"go.sum","path":"go.sum","type":"modified","parent_dir":{"path":".","exist":true}},{"name":"main.go","path":"main.go","type":"modified","parent_dir":{"path":".","exist":true}}]},{"path":"internal/detect","exist":true,"files":[{"name":"detect.go","path":"internal/detect/detect.go","type":"added","parent_dir":{"path":"internal/detect","exist":true}},{"name":"file.go","path":"internal/detect/file.go","type":"added","parent_dir":{"path":"internal/detect","exist":true}}]},{"path":"internal/git","exist":true,"files":[{"name":"git.go","path":"internal/git/git.go","type":"added","parent_dir":{"path":"internal/git","exist":true}}]}]}
```

Directory arguments are ORed: a change is kept when it is under any of them, and an argument matches whole path components (`foo` matches `foo/x` but not `foobar/x`; `.` matches everything). `--ignore` excludes a change when the pattern matches its parent directory or its own path. Invalid `--ignore`, `--group-by` and `--root-marker` patterns are an error.

## Installation

From [binaries](https://github.com/babarot/changed-objects/releases/tag/v0.3.13).

## License

MIT
