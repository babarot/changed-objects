# Changelog

## [v0.4.1](https://github.com/babarot/changed-objects/compare/v0.4.0...v0.4.1) - 2026-12-09

## [v0.4.0](https://github.com/babarot/changed-objects/compare/v0.3.14...v0.4.0) - 2026-12-07
### Breaking Changes
- Switch the CLI to the new range, output and flags by @babarot in https://github.com/babarot/changed-objects/pull/49
### Refactorings
- Add internal/repo, which reads ranges, changes and trees with git by @babarot in https://github.com/babarot/changed-objects/pull/46
- Add internal/objects, which groups changed paths into directories by @babarot in https://github.com/babarot/changed-objects/pull/48
### Others
- Rewrite the README for v0.4 by @babarot in https://github.com/babarot/changed-objects/pull/50

## [v0.3.14](https://github.com/babarot/changed-objects/compare/v0.3.13...v0.3.14) - 2026-12-07
### Bug fixes
- Fix the current branch being taken for main by @babarot in https://github.com/babarot/changed-objects/pull/42
- Fix how directory arguments and --ignore filter changes by @babarot in https://github.com/babarot/changed-objects/pull/43
- Sort dirs and find a root marker at the repository root by @babarot in https://github.com/babarot/changed-objects/pull/44
### Refactorings
- Move the development setup onto mise by @babarot in https://github.com/babarot/changed-objects/pull/39
- Pin how the base commit is chosen with real repositories by @babarot in https://github.com/babarot/changed-objects/pull/40
- Pin the CLI's output with end-to-end golden tests by @babarot in https://github.com/babarot/changed-objects/pull/41

## [v0.3.13](https://github.com/babarot/changed-objects/compare/v0.3.12...v0.3.13) - 2026-10-05

## [v0.3.12](https://github.com/babarot/changed-objects/compare/v0.3.11...v0.3.12) - 2026-10-05
### Others
- Increase test coverage and extract repoOperator interface by @babarot in https://github.com/babarot/changed-objects/pull/28

## [v0.3.11](https://github.com/babarot/changed-objects/compare/v0.3.10...v0.3.11) - 2026-04-17

## [v0.3.10](https://github.com/babarot/changed-objects/compare/v0.3.9...v0.3.10) - 2026-02-19
### New Features
- feat: add --root-marker option to resolve Terraform module roots by @babarot in https://github.com/babarot/changed-objects/pull/24

## [v0.3.9](https://github.com/babarot/changed-objects/compare/v0.3.8...v0.3.9) - 2025-04-08
### Bug fixes
- Fix JSON output for empty results by @babarot in https://github.com/babarot/changed-objects/pull/22

## [v0.3.8](https://github.com/babarot/changed-objects/compare/v0.3.7...v0.3.8) - 2025-04-07
### Bug fixes
- Fix directory grouping when no patterns are specified by @babarot in https://github.com/babarot/changed-objects/pull/20
### Others
- Add tests and some refactorings by @babarot in https://github.com/babarot/changed-objects/pull/17
- Repo Infrastructure Overhaul (tagpr, GitHub Actions, Go 1.23) by @babarot in https://github.com/babarot/changed-objects/pull/18

## [v0.3.7](https://github.com/babarot/changed-objects/compare/v0.3.4...v0.3.7) - 2023-02-06
- Support multiple groupBy by @babarot in https://github.com/babarot/changed-objects/pull/16

## [v0.3.6](https://github.com/babarot/changed-objects/compare/v0.3.4...v0.3.6) - 2023-02-06
- Support multiple groupBy by @babarot in https://github.com/babarot/changed-objects/pull/16

## [v0.3.5](https://github.com/babarot/changed-objects/compare/v0.3.4...v0.3.5) - 2023-02-06
- Support multiple groupBy by @babarot in https://github.com/babarot/changed-objects/pull/16

## [v0.3.4](https://github.com/babarot/changed-objects/compare/v0.3.3...v0.3.4) - 2023-02-04
- Improve groupBy logic by @babarot in https://github.com/babarot/changed-objects/pull/15

## [v0.3.3](https://github.com/babarot/changed-objects/compare/v0.3.2...v0.3.3) - 2023-02-01
- Fix filter (type) logic by @babarot in https://github.com/babarot/changed-objects/pull/14

## [v0.3.2](https://github.com/babarot/changed-objects/compare/v0.3.1...v0.3.2) - 2023-02-01
- Re-back dir-exist flag by @babarot in https://github.com/babarot/changed-objects/pull/13

## [v0.3.1](https://github.com/babarot/changed-objects/compare/v0.3.0...v0.3.1) - 2023-02-01
- Add --parent-dir option by @babarot in https://github.com/babarot/changed-objects/pull/12

## [v0.3.0](https://github.com/babarot/changed-objects/compare/v0.1.16...v0.3.0) - 2023-02-01
- Refactor by @babarot in https://github.com/babarot/changed-objects/pull/10
- v0.2.0 by @babarot in https://github.com/babarot/changed-objects/pull/11

## [v0.2.0](https://github.com/babarot/changed-objects/compare/v0.1.16...v0.2.0) - 2023-02-01
- Refactor by @babarot in https://github.com/babarot/changed-objects/pull/10
- v0.2.0 by @babarot in https://github.com/babarot/changed-objects/pull/11

## [v0.1.16](https://github.com/babarot/changed-objects/compare/v0.1.15...v0.1.16) - 2022-12-14
- Add Ignore pattern flag by @babarot in https://github.com/babarot/changed-objects/pull/9

## [v0.1.15](https://github.com/babarot/changed-objects/compare/v0.1.14...v0.1.15) - 2022-09-08
- Add `--dir-exist` flag and `--dir-not-exist` by @babarot in https://github.com/babarot/changed-objects/pull/8

## [v0.1.14](https://github.com/babarot/changed-objects/compare/v0.1.13...v0.1.14) - 2022-05-24
- Change current branch logic by @babarot in https://github.com/babarot/changed-objects/pull/7

## [v0.1.13](https://github.com/babarot/changed-objects/compare/v0.1.12...v0.1.13) - 2022-05-24
- Add merge-base option by @babarot in https://github.com/babarot/changed-objects/pull/6

## [v0.1.12](https://github.com/babarot/changed-objects/compare/v0.1.11...v0.1.12) - 2022-04-13
- Change filtering logic by @babarot in https://github.com/babarot/changed-objects/pull/5

## [v0.1.11](https://github.com/babarot/changed-objects/compare/v0.1.10...v0.1.11) - 2022-04-13
- Change the behavior on args by @babarot in https://github.com/babarot/changed-objects/pull/4

## [v0.1.10](https://github.com/babarot/changed-objects/compare/v0.1.9...v0.1.10) - 2022-04-12
- Support merge commit by @babarot in https://github.com/babarot/changed-objects/pull/3

## [v0.1.9](https://github.com/babarot/changed-objects/compare/v0.1.8...v0.1.9) - 2022-04-06
- New version by @babarot in https://github.com/babarot/changed-objects/pull/2

## [v0.1.8](https://github.com/babarot/changed-objects/compare/v0.1.7...v0.1.8) - 2022-02-17
- Rm license file by @babarot in https://github.com/babarot/changed-objects/pull/1

## [v0.1.7](https://github.com/babarot/changed-objects/compare/v0.1.6...v0.1.7) - 2020-02-14

## [v0.1.6](https://github.com/babarot/changed-objects/compare/v0.1.5...v0.1.6) - 2020-02-03

## [v0.1.5](https://github.com/babarot/changed-objects/compare/v0.1.4...v0.1.5) - 2020-02-03
