#!/usr/bin/env bash
# Releases the command line tool, and the library first when the CLI needs it. Run it on an up to date master:
#
#   scripts/release.sh <version> [lib-version]      (or, from the repository root: just release-cli <version>)
#
# When cli/go.mod already names the code in lib/, it tags cli/v<version> and pushes the tag, which starts the release.
# When it does not, it tags lib/v<lib-version> (the same number unless said), makes a branch that requires it, and stops:
# master takes changes through pull requests. Merge that one and run the same command again.
#
# It asks before it pushes a tag: the Go module proxy keeps a version for good, so a pushed tag cannot be taken back.
set -euo pipefail

usage="usage: scripts/release.sh <version> [lib-version]"
version="${1:?$usage}"
version="${version#v}"
lib_version="${2:-$version}"
lib_version="${lib_version#v}"

fail() {
  echo "$*" >&2
  exit 1
}
confirm() {
  printf '%s A pushed version cannot be taken back. Continue? [y/N] ' "$1"
  local answer=""
  read -r answer || true
  case "$answer" in y | Y | yes) ;; *) fail "Nothing more was done." ;; esac
}

for v in "$version" "$lib_version"; do
  [[ "$v" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || fail "\"$v\" is not a version like 0.11.0"
done

# A tag that could not be pushed is removed again, or the next run would take it for a released one.
tag_and_push() {
  git tag -a "$1" -m "$2"
  if ! git push origin "refs/tags/$1"; then
    git tag -d "$1" >/dev/null
    fail "Could not push $1. Nothing was released."
  fi
}

scripts="$(cd "$(dirname "$0")" && pwd)"
cd "$scripts/../.."

[ "$(git rev-parse --abbrev-ref HEAD)" = master ] || fail "Releases are made from master: git switch master"
[ -z "$(git status --porcelain)" ] || fail "There are changes that are not committed. Commit them or put them aside first."
git fetch --quiet --tags origin
[ "$(git rev-parse HEAD)" = "$(git rev-parse origin/master)" ] || fail "master is not the same as origin/master: git pull"
[ -z "$(git tag -l "cli/v$version")" ] || fail "cli/v$version exists already."

commit="$(git rev-parse --short HEAD)"

if "$scripts/check-lib-version.sh" >/dev/null 2>&1; then
  confirm "Tag cli/v$version on $commit and push it, which releases the CLI."
  tag_and_push "cli/v$version" "cli v$version"
  echo "Pushed cli/v$version. The release-cli workflow builds and publishes it."
  exit 0
fi

# The CLI needs a lib release first. One made earlier, and not yet required, is used again.
released=""
for tag in $(git tag -l 'lib/v*' --sort=-v:refname); do
  if "$scripts/check-lib-version.sh" "${tag#lib/}" >/dev/null 2>&1; then
    released="${tag#lib/v}"
    break
  fi
done

branch="release/cli-v$version"
[ -z "$(git branch --list "$branch")" ] || fail "The branch $branch exists: merge its pull request, or delete it and run this again."

if [ -n "$released" ]; then
  lib_version="$released"
  echo "lib/v$lib_version is already the code in lib/."
else
  [ -z "$(git tag -l "lib/v$lib_version")" ] || fail "lib/v$lib_version exists and is not the code in lib/: give a newer lib version."
  confirm "lib/ has changes the CLI does not require yet. Tag lib/v$lib_version on $commit and push it."
  tag_and_push "lib/v$lib_version" "lib v$lib_version"
fi

# A step that fails before the commit leaves master checked out and no half-made branch, so the command can be run again.
# The lib tag stays and is used then.
undo() {
  git checkout --quiet -- cli
  git switch --quiet master
  git branch --quiet -D "$branch"
  echo "Nothing was committed. Run this again once that is put right." >&2
}
git switch --quiet -c "$branch"
trap undo EXIT
(
  cd cli
  GOWORK=off go get "github.com/githugt/flowi/lib@v$lib_version"
  GOWORK=off go mod tidy
  GOWORK=off go build ./...
  git add go.mod go.sum
)
git commit --quiet -m "chore(cli): require lib v$lib_version"
trap - EXIT
if ! git push --quiet --set-upstream origin "$branch"; then
  git switch --quiet master
  fail "Could not push $branch. It is committed here: push it and open its pull request."
fi
git switch --quiet master

echo
echo "Pushed $branch. Open a pull request for it, merge it, then:"
echo "  git pull && just release-cli $version"
