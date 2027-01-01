#!/usr/bin/env bash
# Says whether the CLI can be released as this commit is: cli/go.mod must name a released flowi/lib, and that release
# must be the code in lib/. `go install` builds the CLI with the lib that go.mod names, while this repository and the
# release archives build it with lib/ (go.work), so when the two differ one tag is two different programs.
#
#   scripts/check-lib-version.sh              is the release go.mod names the code in lib/?
#   scripts/check-lib-version.sh v0.11.0      is this release the code in lib/?
#
# The release workflow (.github/workflows/release-cli.yml) runs it before anything is published, and scripts/release.sh
# before it tags. It needs the lib/v* tags, so a checkout for it has its history.
set -euo pipefail

cd "$(dirname "$0")/.."
module=github.com/githugt/flowi/lib
root="$(git rev-parse --show-toplevel)"
version="${1:-$(awk -v m="$module" '$1 == m { print $2 } $1 == "require" && $2 == m { print $3 }' go.mod)}"

if [ -z "$version" ]; then
  echo "cli/go.mod does not require $module" >&2
  exit 1
fi
if ! git rev-parse -q --verify "refs/tags/lib/$version" >/dev/null; then
  echo "cli/go.mod requires lib $version, which is not a released version: there is no tag lib/$version." >&2
  echo "Release lib first: just release-cli <version>" >&2
  exit 1
fi

# What cannot change the program is left out: tests, their data, and the module's own notes and tool settings.
changed="$(git -C "$root" diff --name-only "refs/tags/lib/$version" HEAD -- lib \
  ':(exclude,glob)lib/**/*_test.go' ':(exclude,glob)lib/**/testdata/**' \
  ':(exclude,glob)lib/*.md' ':(exclude,glob)lib/*.toml' ':(exclude,glob)lib/.*' ':(exclude)lib/Justfile')"

if [ -n "$changed" ]; then
  echo "lib/ has changed since lib/$version, which cli/go.mod requires:" >&2
  echo "$changed" | head -n 10 | sed 's/^/  /' >&2
  echo "Release lib first: just release-cli <version>" >&2
  exit 1
fi
echo "cli/go.mod requires lib $version, which is the code in lib/."
