changed-objects
===============

[![Test](https://github.com/babarot/changed-objects/actions/workflows/test.yaml/badge.svg)](https://github.com/babarot/changed-objects/actions/workflows/test.yaml)

changed-objects lists the files a Git branch changes, and the directories they are in, as JSON.

It is made for CI in a repository that holds many things to deploy, such as Terraform root modules, Kubernetes manifests or services: find the directories a pull request touches, and run the jobs for those directories only.

- Compares HEAD with the commit a pull request would be compared with, without being told which: `origin/main` on a branch, the previous commit on main
- Tells added, modified and deleted files apart, and whether each directory still exists, so a deleted directory can be handled as one
- Groups the files into the directories you deploy from, by a glob pattern or by a file that marks them (`*.tf`)
- Filters by directory, by glob pattern and by the type of change

## Installation

Download a binary from the [releases](https://github.com/babarot/changed-objects/releases/tag/v0.3.13).

Or run it with Nix:

```console
$ nix run github:babarot/nur-packages#changed-objects
```

Or install it with Go:

```console
$ go install github.com/babarot/changed-objects@latest
```

## Usage

Run it at the root of a Git repository. On a branch, it prints what the branch changes against `origin/main`:

```console
$ changed-objects | jq -c '.files[] | [.path, .type]'
["docs/usage.md","modified"]
["legacy/old.sh","deleted"]
["terraform/envs/dev/outputs.tf","added"]
["terraform/envs/prod/files/policy.json","modified"]
["terraform/envs/prod/main.tf","modified"]
```

The same changes, by directory:

```console
$ changed-objects | jq -c '.dirs[] | {path, exist, files: [.files[].name]}'
{"path":"docs","exist":true,"files":["usage.md"]}
{"path":"legacy","exist":false,"files":["old.sh"]}
{"path":"terraform/envs/dev","exist":true,"files":["outputs.tf"]}
{"path":"terraform/envs/prod","exist":true,"files":["main.tf"]}
{"path":"terraform/envs/prod/files","exist":true,"files":["policy.json"]}
```

To get the Terraform root modules under `terraform/` that a pull request touches and that still exist, as a list for a CI matrix:

```console
$ changed-objects --root-marker='*.tf' terraform | jq -c '[.dirs[] | select(.exist) | .path]'
["terraform/envs/dev","terraform/envs/prod"]
```

### Which commit it compares with

- On the default branch (`main`, or `--default-branch`), HEAD is compared with its parent. After a pull request is merged with a merge commit, that is everything the pull request brought in.
- On any other branch, or with a detached HEAD as in a CI checkout, HEAD is compared with `origin/<default branch>`. When that ref is missing, the commit `origin/HEAD` points at is used instead.
- With `--merge-base=<ref>`, HEAD is compared with the merge base of `<ref>` and HEAD. Use `--merge-base=origin/main` when main may have moved on since the branch was cut; without it, the commits main got since then show up as changes that undo them.

It reads the commits from the local repository and fetches nothing, so `origin/<default branch>` must be fetched first. In GitHub Actions, check out with `fetch-depth: 0`.

### Filtering

- Arguments keep the changes under any of the directories given. A directory matches whole path components: `foo` matches `foo/a.txt` and `foo/bar/b.txt`, not `foobar/c.txt`.
- `--type` keeps the changes of that type: `added`, `modified` or `deleted`. Repeat it to keep more than one.
- `--ignore` drops the changes whose path, or whose directory, matches the glob pattern. Repeat it for more patterns.
- `--dir-exist=true` keeps the changes whose directory still exists, and `--dir-exist=false` those whose directory is gone. It looks at the directory each file is directly in, before any grouping; to keep the grouped directories that still exist, select on their `exist` in the output instead, as above.

```console
$ changed-objects --ignore='**/*.md' --type=added --type=modified | jq -c '[.files[].path]'
["terraform/envs/dev/outputs.tf","terraform/envs/prod/files/policy.json","terraform/envs/prod/main.tf"]
```

Patterns are glob patterns with `**`, as [doublestar](https://github.com/bmatcuk/doublestar) reads them. An invalid pattern is an error.

### Grouping into directories

By default, `dirs` has one entry per directory a changed file is directly in. Two options group the files into the directories you deploy from instead:

- `--group-by=<pattern>` puts each file into the shallowest directory containing it that matches the pattern. Files in no such directory are left out of `dirs`.
- `--root-marker=<pattern>` puts each file into the nearest directory containing it, up to the repository root, that has a file matching the pattern. Files in no such directory are left out of `dirs`.

With both, the files are grouped by `--group-by` first, and the marker is looked for from each group's directory upward.

```console
$ changed-objects --group-by='terraform/envs/*' | jq -c '.dirs[] | {path, files: [.files[].path]}'
{"path":"terraform/envs/dev","files":["terraform/envs/dev/outputs.tf"]}
{"path":"terraform/envs/prod","files":["terraform/envs/prod/files/policy.json","terraform/envs/prod/main.tf"]}
```

`files` always lists every change that passed the filters, grouped or not.

### Output

```json
{
  "files": [
    {
      "name": "main.tf",
      "path": "terraform/envs/prod/main.tf",
      "type": "modified",
      "parent_dir": {
        "path": "terraform/envs/prod",
        "exist": true
      }
    }
  ],
  "dirs": [
    {
      "path": "terraform/envs/prod",
      "exist": true,
      "files": [
        {
          "name": "main.tf",
          "path": "terraform/envs/prod/main.tf",
          "type": "modified",
          "parent_dir": {
            "path": "terraform/envs/prod",
            "exist": true
          }
        }
      ]
    }
  ]
}
```

- Paths are relative to the repository root.
- `type` is `added`, `modified` or `deleted`. A renamed file is a deletion of the old path and an addition of the new one.
- `exist` tells whether the directory exists in the working tree.
- `dirs` is sorted by path, and so are the files of each directory. With no changes, both `files` and `dirs` are empty arrays.

### Options

```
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

### Logging

Set `LOG` to `trace`, `debug`, `info`, `warn` or `error` to print logs to standard error, or also set `LOG_PATH` to append them to that file instead. The JSON on standard output is the same either way.

## GitHub Actions

[babarot/action-changed-objects](https://github.com/babarot/action-changed-objects) runs changed-objects as an action and gives its JSON as an output.

## License

MIT
