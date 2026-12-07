#!/usr/bin/env bash
# Print the -ldflags that stamp the version and revision into changed-objects,
# as .goreleaser.yaml does for a release.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
echo "-X main.Version=$(git -C "$root" describe --tags --abbrev=0 --always) -X main.Revision=$(git -C "$root" rev-parse --verify --short HEAD)"
