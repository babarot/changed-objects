changed-objects
===============

[![Test](https://github.com/babarot/changed-objects/actions/workflows/test.yaml/badge.svg)](https://github.com/babarot/changed-objects/actions/workflows/test.yaml)

changed-objects lists the files a Git branch changes, and the directories they are in, as JSON.

It is made for CI in a repository that holds many things to deploy, such as Terraform root modules, Kubernetes manifests or services: find the directories a pull request touches, and run the jobs for those directories only.

- Compares HEAD with what a pull request would be compared with, by default: the merge base with `origin/main` on a branch, the previous commit on main
- Tells whether each directory was added, modified or deleted, judging from the two commits alone, so a deleted Terraform root module can be destroyed rather than planned
- Groups the files into the directories you deploy from, by a glob pattern or by a file that marks them (`*.tf`)
- Detects renamed files
- Filters by path, by glob pattern, by the type of change and by the status of the directory

## Installation

Download a binary from the [releases](https://github.com/babarot/changed-objects/releases/tag/v0.4.1).

Or run it with Nix:

```console
$ nix run github:babarot/nur-packages#changed-objects
```

Or install it with Go:

```console
$ go install github.com/babarot/changed-objects@latest
```

It runs `git`, version 2.15 or later.

## Verifying a release

Each archive of a release, and its checksums file, comes with a [build provenance attestation](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-to-establish-provenance-for-builds) made by the release workflow. Check that an archive you downloaded was built by that workflow from this repository with the [GitHub CLI](https://cli.github.com/manual/gh_attestation_verify):

```bash
gh attestation verify changed-objects_Darwin_arm64.tar.gz \
  --repo babarot/changed-objects \
  --signer-workflow babarot/changed-objects/.github/workflows/release.yaml \
  --source-ref refs/heads/main
```

A checksum taken from the same release only shows that the download matches that release; the attestation also shows that the archive was built by this repository's release workflow, not uploaded from somewhere else. Releases before the first one with attestations have none.

## Usage

Run it anywhere in a Git repository. On a branch, it prints what the branch changes:

```console
$ changed-objects | jq -c '.files[] | [.path, .type]'
["docs/usage.md","modified"]
["legacy/old.sh","deleted"]
["terraform/envs/dev/main.tf","deleted"]
["terraform/envs/dev/outputs.tf","deleted"]
["terraform/envs/prod/files/policy.json","deleted"]
["terraform/envs/prod/main.tf","modified"]
["terraform/envs/qa/main.tf","added"]
["terraform/envs/stg/main.tf","renamed"]
["terraform/envs/stg/stg.tf","renamed"]
["terraform/modules/vpc/main.tf","modified"]
```

The Terraform root modules under `terraform/` that the branch touches, leaving out the shared modules:

```console
$ changed-objects --root-marker '*.tf' --exclude 'terraform/modules/**' terraform | jq -c '.dirs[] | {path, status}'
{"path":"terraform/envs/dev","status":"deleted"}
{"path":"terraform/envs/prod","status":"modified"}
{"path":"terraform/envs/qa","status":"added"}
{"path":"terraform/envs/stg","status":"modified"}
```

`dev` was deleted as a whole. `prod` only lost `prod/files/`, so it is still a root module and is modified. As lists for a CI matrix, one of the root modules to plan and one of those to destroy:

```console
$ changed-objects --root-marker '*.tf' --exclude 'terraform/modules/**' --status added,modified terraform | jq -c '[.dirs[].path]'
["terraform/envs/prod","terraform/envs/qa","terraform/envs/stg"]
$ changed-objects --root-marker '*.tf' --exclude 'terraform/modules/**' --status deleted terraform | jq -c '[.dirs[].path]'
["terraform/envs/dev"]
```

### Which commits it compares

The head is HEAD, or `--head <rev>`. The base is:

- With no `--base`, the merge base of `origin/<base branch>` and the head. The base branch is the one `origin/HEAD` points at, or `main`, or `--base-branch <name>`; pass it for a pull request to another branch, since a CI checkout often has no `origin/HEAD`. The commits the base branch got after the branch was cut do not show up.
- With no `--base`, when the head is already on the base branch (a push to main, or a commit of main checked out detached), the head's first parent. For a merge commit, that is what the pull request brought in. For the first commit of a repository, it is the empty tree, and `base` is `null` in the output.
- `--base <rev>`: that commit as it is. Pass the commit before a push, for instance, to see all the commits the push brought in.
- `--base <rev> --merge-base`: the merge base of that commit and the head. Pass the base commit of a pull request, for instance; changes the base branch got later do not show up.

Compared with `origin/main` itself, the root module `sandbox` that main got after the branch was cut shows up as deleted. The default leaves it out:

```console
$ changed-objects --base origin/main terraform/envs | jq -c '.dirs[] | {path, status}'
{"path":"terraform/envs/dev","status":"deleted"}
{"path":"terraform/envs/prod","status":"modified"}
{"path":"terraform/envs/prod/files","status":"deleted"}
{"path":"terraform/envs/qa","status":"added"}
{"path":"terraform/envs/sandbox","status":"deleted"}
{"path":"terraform/envs/stg","status":"modified"}
$ changed-objects terraform/envs | jq -c '.dirs[] | {path, status}'
{"path":"terraform/envs/dev","status":"deleted"}
{"path":"terraform/envs/prod","status":"modified"}
{"path":"terraform/envs/prod/files","status":"deleted"}
{"path":"terraform/envs/qa","status":"added"}
{"path":"terraform/envs/stg","status":"modified"}
```

It reads the commits from the local repository and fetches nothing, so `origin/<base branch>` must be fetched first. A shallow clone that lacks the merge base or the parent is an error; in GitHub Actions, check out with `fetch-depth: 0`.

### Filtering

- `PATH` arguments keep the paths that match any of them, or are below a directory that does. `terraform` keeps everything below it, and a pattern such as `terraform/*/prod` works too.
- `--exclude <pattern>` drops the paths that match the pattern, or are below a directory that does. Repeat it for more patterns.
- `--type <type>` keeps the paths of these types of change: `added`, `modified`, `deleted` or `renamed`. The new path of a rename also counts as added, and the old path as deleted, so `--type added,modified` keeps the new path and `--type deleted` the old one.
- `--status <status>` keeps the directories with these statuses (see below): `added`, `modified` or `deleted`. It looks at the directories after grouping, and does not change `files`.

`--type` and `--status` take a comma-separated list, and can be repeated.

```console
$ changed-objects --type added,modified --exclude '**/*.md' | jq -c '[.files[].path]'
["terraform/envs/prod/main.tf","terraform/envs/qa/main.tf","terraform/envs/stg/stg.tf","terraform/modules/vpc/main.tf"]
$ changed-objects --type deleted | jq -c '[.files[].path]'
["legacy/old.sh","terraform/envs/dev/main.tf","terraform/envs/dev/outputs.tf","terraform/envs/prod/files/policy.json","terraform/envs/stg/main.tf"]
```

Patterns are glob patterns with `**` and `{a,b}`, as [doublestar](https://github.com/bmatcuk/doublestar) reads them, matched against paths from the repository root. An invalid pattern is an error.

### Grouping into directories

By default, `dirs` has one entry per directory a changed path is directly in. One of these groups the paths into the directories you deploy from instead:

- `--group-by <pattern>` puts each path into the shallowest directory above it that matches the pattern. The repository root is never one.
- `--root-marker <pattern>` puts each path into the nearest directory above it, up to the repository root, that has a file matching the pattern. For a deleted path, and the old path of a rename, the marker is looked for in the base commit; for the others, in the head.

They cannot be used together. A path that goes into no directory is left out of `dirs`, and stays in `files`.

```console
$ changed-objects --group-by 'terraform/envs/*' | jq -c '.dirs[] | {path, status, files: [.files[].path]}'
{"path":"terraform/envs/dev","status":"deleted","files":["terraform/envs/dev/main.tf","terraform/envs/dev/outputs.tf"]}
{"path":"terraform/envs/prod","status":"modified","files":["terraform/envs/prod/files/policy.json","terraform/envs/prod/main.tf"]}
{"path":"terraform/envs/qa","status":"added","files":["terraform/envs/qa/main.tf"]}
{"path":"terraform/envs/stg","status":"modified","files":["terraform/envs/stg/main.tf","terraform/envs/stg/stg.tf"]}
```

The status of a directory comes from whether it is there in the base and in the head commit: `modified` if in both, `added` if in the head only, `deleted` if in the base only. With `--root-marker`, it is there when it has a file matching the marker, so a root module that loses its last `.tf` file is deleted even if other files are left. Otherwise, it is there when it has any file below it.

### Output

```console
$ changed-objects terraform/envs/stg | jq .
{
  "base": "dfc96b48a6fcac29a342061148497abe3c4f0b46",
  "head": "1fa42092ea4c33f4b85b9d54691a26c19ce0b336",
  "files": [
    {
      "path": "terraform/envs/stg/main.tf",
      "type": "renamed",
      "to": "terraform/envs/stg/stg.tf"
    },
    {
      "path": "terraform/envs/stg/stg.tf",
      "type": "renamed",
      "from": "terraform/envs/stg/main.tf"
    }
  ],
  "dirs": [
    {
      "path": "terraform/envs/stg",
      "status": "modified",
      "files": [
        {
          "path": "terraform/envs/stg/main.tf",
          "type": "renamed",
          "to": "terraform/envs/stg/stg.tf"
        },
        {
          "path": "terraform/envs/stg/stg.tf",
          "type": "renamed",
          "from": "terraform/envs/stg/main.tf"
        }
      ]
    }
  ]
}
```

- `base` and `head` are the commits compared. `base` is `null` for the empty tree.
- `files` lists every path that passed the filters, grouped or not. `type` is `added`, `modified`, `deleted` or `renamed`. A rename is two entries: the old path with `to`, and the new path with `from`. A filter can keep one of them only.
- `dirs[].files` lists the paths in that directory, in the same form.
- Paths are relative to the repository root, wherever it is run from. Everything is sorted by path. With no changes, `files` and `dirs` are empty arrays and the exit code is 0.

### Options

```
Usage:
  changed-objects [OPTIONS] [PATH...]

Application Options:
      --base=REV                     Compare with this commit. Without it, the
                                     merge base of origin/<base branch> and the
                                     head, or the head's first parent when the
                                     head is already on that branch
      --merge-base                   Compare with the merge base of --base and
                                     the head instead of --base itself. Needs
                                     --base
      --head=REV                     The commit to compare (default: HEAD)
      --base-branch=NAME             The branch on origin to compare with when
                                     --base is not given (default: the branch
                                     origin/HEAD points at, or main)
      --type=TYPE[,TYPE...]          Keep the paths of these types of change:
                                     added, modified, deleted, renamed
      --exclude=PATTERN              Drop the paths that match the pattern, or
                                     are below a directory that does
      --group-by=PATTERN             Group the paths into the shallowest
                                     directory above them that matches the
                                     pattern
      --root-marker=PATTERN          Group the paths into the nearest directory
                                     above them that has a file matching the
                                     pattern (e.g. *.tf)
      --status=STATUS[,STATUS...]    Keep the directories with these statuses:
                                     added, modified, deleted
  -C=DIR                             Run on the repository that contains DIR
                                     (default: .)
      --debug                        Print what is decided and the git commands
                                     run to standard error
  -v, --version                      Show the version

Help Options:
  -h, --help                         Show this help message

Arguments:
  PATH:                              Keep the paths that match the pattern, or
                                     are below a directory that does
```

`--debug` prints which commits were chosen and why, and the git commands run, to standard error. The JSON on standard output is the same either way.

### Migrating from v0.3

v0.4 changes the flags and the output.

| v0.3 | v0.4 |
|---|---|
| No `--base` on a branch: compared with `origin/main` itself | Compared with the merge base. For the old result, pass `--base origin/main` |
| `--merge-base=origin/main` | Not needed: it is the default on a branch |
| `--merge-base=<rev>` | `--base <rev> --merge-base`. `--merge-base` without `--base` is an error |
| `--default-branch`, `-b` | `--base-branch` |
| `--ignore` | `--exclude`, which also drops the paths below a matching directory |
| `--dir-exist=true` | `--status added,modified`, which drops entries from `dirs` only, not from `files` |
| `--dir-exist=false` | `--status deleted`, likewise |
| `--type=added --type=modified` | Works as it is, and so does `--type added,modified`. The new path of a rename is kept too, and `--type deleted` keeps the old path |
| `--group-by` with `--root-marker` | An error. Use one of them |
| `LOG`, `LOG_PATH` | `--debug` |
| `.files[].name`, `.files[].parent_dir.path` | Gone. Take them from `path` |
| `.files[].parent_dir.exist` | Gone. Use `.dirs[].status` |
| `.dirs[].exist` | `.dirs[].status`, decided from the two commits rather than the working tree |
| A rename as a deletion and an addition | `type: renamed`, with `from` on the new path and `to` on the old one |

## GitHub Actions

[babarot/action-changed-objects](https://github.com/babarot/action-changed-objects) runs changed-objects as an action and gives its JSON as an output.

## License

MIT
