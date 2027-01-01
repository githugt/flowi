#!/usr/bin/env bash
# Releases the desktop app: tags app/v<version> and pushes the tag, which starts the release-app workflow. Run it on an
# up to date master:
#
#   scripts/release.sh <version>      (or, from the repository root: just release-app <version>)
#
# The app builds with the lib/ in this repository, so no lib release has to come first.
# It asks before it pushes the tag: the tag publishes the packages.
set -euo pipefail

usage="usage: scripts/release.sh <version>"
[ "$#" -eq 1 ] || { echo "$usage" >&2; exit 1; }
version="${1#v}"

fail() {
  echo "$*" >&2
  exit 1
}

[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || fail "\"$version\" is not a version like 0.11.0"

cd "$(dirname "$0")/../.."

[ "$(git rev-parse --abbrev-ref HEAD)" = master ] || fail "Releases are made from master: git switch master"
[ -z "$(git status --porcelain)" ] || fail "There are changes that are not committed. Commit them or put them aside first."
git fetch --quiet --tags origin
[ "$(git rev-parse HEAD)" = "$(git rev-parse origin/master)" ] || fail "master is not the same as origin/master: git pull"
[ -z "$(git tag -l "app/v$version")" ] || fail "app/v$version exists already."

commit="$(git rev-parse --short HEAD)"
tag="app/v$version"

# The app shows the newest release of its changelog as "What's new". This does not stop a release.
if ! grep -qF "## [$version]" app/CHANGELOG.md; then
  echo "app/CHANGELOG.md has no entry for $version, so \"What's new\" in the app will not describe this release."
fi
echo "The release workflow runs no tests: check that CI passed on $commit."

printf 'Tag %s on %s and push it, which releases the app. Continue? [y/N] ' "$tag" "$commit"
answer=""
read -r answer || true
case "$answer" in y | Y | yes) ;; *) fail "Nothing was done." ;; esac

# A tag that could not be pushed is removed again, or the next run would take it for a released one.
git tag -a "$tag" -m "app v$version"
if ! git push origin "refs/tags/$tag"; then
  git tag -d "$tag" >/dev/null
  fail "Could not push $tag. Nothing was released."
fi
echo "Pushed $tag. The release-app workflow builds and publishes it."
