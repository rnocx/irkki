#!/bin/sh
# Build the documentation site.
#
#   scripts/build-docs.sh <output-dir>
#
# Needs Python 3.11 or newer and the packages in requirements-docs.txt. Zensical
# only writes inside its own project directory, so the sources are copied to a
# temporary one first. This keeps the build output and cache out of the repository.
set -eu

[ $# -eq 1 ] || { echo "usage: $0 <output-dir>" >&2; exit 2; }
root=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$1"
out=$(cd "$1" && pwd)
if [ -n "$(ls -A "$out")" ]; then
  echo "output directory is not empty: $out" >&2
  exit 1
fi

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
cp -R "$root/mkdocs.yml" "$root/docs" "$root/overrides" "$stage/"

# GitHub needs \| for a pipe inside a table cell, even in a code span. The
# generator prints that backslash, and reads a bare pipe in a code span correctly.
for page in "$stage"/docs/*.md; do
  sed '/^|/s/\\|/|/g' "$page" > "$page.tmp"
  mv "$page.tmp" "$page"
done

# Strict mode turns a broken page link or anchor into a failed build.
(cd "$stage" && zensical build --strict)
cp -R "$stage/site/." "$out/"
