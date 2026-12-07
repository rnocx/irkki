#!/bin/sh
# Build release archives for the terminal client.
#
#   scripts/release.sh 0.3.0 [output-dir]
#
# Writes irkki_<version>_<os>_<arch>.tar.gz (.zip for Windows) and
# SHA256SUMS-<version> into output-dir (default: dist). It builds and checksums
# only; publishing to GitHub is a separate step (see docs/development.md).
#
# The version must be the tag v<version> on the current commit, and the tree
# must be clean, unless ALLOW_DIRTY=1 (for trial builds).
set -eu

version=${1:-}
out=${2:-dist}
if [ -z "$version" ]; then
	echo "usage: $0 <version> [output-dir]" >&2
	exit 2
fi
version=${version#v}
case $version in
*[!0-9A-Za-z.+-]* | "")
	echo "invalid version: $version" >&2
	exit 2
	;;
esac

cd "$(dirname "$0")/.."

if [ "${ALLOW_DIRTY:-0}" != 1 ]; then
	if [ -n "$(git status --porcelain)" ]; then
		echo "the working tree has uncommitted changes (ALLOW_DIRTY=1 to build anyway)" >&2
		exit 1
	fi
	if [ "$(git rev-parse "v$version^{commit}" 2>/dev/null)" != "$(git rev-parse HEAD)" ]; then
		echo "tag v$version does not point at HEAD (ALLOW_DIRTY=1 to build anyway)" >&2
		exit 1
	fi
fi

if command -v sha256sum >/dev/null 2>&1; then
	sum() { sha256sum "$@"; }
else
	sum() { shasum -a 256 "$@"; }
fi

# SOURCE_DATE_EPOCH makes the stamped build time repeatable.
epoch=${SOURCE_DATE_EPOCH:-$(date +%s)}
built=$(date -u -r "$epoch" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d "@$epoch" +%Y-%m-%dT%H:%M:%SZ)
pkg=github.com/rnocx/irkki
ldflags="-s -w -X main.version=$version -X $pkg/internal/version.Version=$version -X $pkg/internal/version.BuildDate=$built"

mkdir -p "$out"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
: >"$out/SHA256SUMS-$version"

for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64; do
	os=${target%/*}
	arch=${target#*/}
	name=irkki_${version}_${os}_${arch}
	bin=irkki
	[ "$os" = windows ] && bin=irkki.exe
	mkdir -p "$work/$name"
	echo "building $name"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "$ldflags" -o "$work/$name/$bin" ./cmd/irkki
	cp LICENSE THIRD_PARTY_NOTICES.md README.md "$work/$name/"
	if [ "$os" = windows ]; then
		archive=$name.zip
		(cd "$work" && zip -qr "$archive" "$name")
	else
		archive=$name.tar.gz
		(cd "$work" && tar czf "$archive" "$name")
	fi
	mv "$work/$archive" "$out/$archive"
	(cd "$out" && sum "$archive") >>"$out/SHA256SUMS-$version"
done

echo "wrote $out/*_${version}_* and $out/SHA256SUMS-$version (built $built)"
