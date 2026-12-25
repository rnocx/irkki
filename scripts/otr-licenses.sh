#!/bin/sh
# Put the license texts of the bundled OTR libraries into a release, with a note
# of their versions and where their source is. scripts/bundle-otr.sh runs it.
#
#   scripts/otr-licenses.sh LIBDIR DOCDIR ORIGINS
#
# LIBDIR holds the bundled libraries and DOCDIR receives flat LICENSE-* files.
# ORIGINS has a "name path" line for each library, saying what it was copied
# from. Every file in LIBDIR needs a license under packaging/licenses and a
# known package, or the script fails.
#
# The libraries are LGPL, so their source has to be offered from wherever the
# binaries are. With IRKKI_OTR_SOURCES set to a directory, the source archives
# and patches of exactly these versions are downloaded into it, to be attached
# to the release. That needs Homebrew on macOS and deb-src entries on Linux.
set -eu
if [ "$#" -ne 3 ]; then
    echo "usage: $0 LIBDIR DOCDIR ORIGINS" >&2
    exit 2
fi
libdir=$1
docdir=$2
origins=$3
licenses=$(cd "$(dirname "$0")/.." && pwd -P)/packaging/licenses
sources=${IRKKI_OTR_SOURCES:-}
die() { echo "$0: $*" >&2; exit 1; }
mkdir -p "$docdir"
[ -z "$sources" ] || { mkdir -p "$sources"; sources=$(cd "$sources" && pwd -P); }
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
note=$work/note

cat >"$note" <<'NOTE'
These libraries come with this copy of Irkki as separate shared files. They are
under the GNU Lesser General Public License, version 2.1 (libotr) or 2.1 and
later (the others). The LICENSE-<library>-* files hold the license texts and
authors. Their load paths were rewritten so they find each other here; the code
is unchanged. You may replace any of them with your own build of a compatible
version. On macOS, sign the app again afterwards:
codesign --force --deep --sign - Irkki.app
NOTE
if [ -n "$sources" ]; then
    cat >>"$note" <<'NOTE'

The source archives of exactly these versions are attached to the Irkki release
this copy came from: https://github.com/rnocx/irkki/releases
NOTE
fi

# field FORMULA KEY reads one value from Homebrew's description of a formula.
field() { plutil -extract "formulae.0.$2" raw -o - "$work/$1.json"; }

homebrew() {
    dir=$(cd "$(dirname "$1")" && pwd -P)
    case $dir in
    */Cellar/*) ;;
    *) die "$1 is not from Homebrew, so its version and source are unknown" ;;
    esac
    formula=${dir#*/Cellar/}
    version=${formula#*/}
    version=${version%%/*}
    formula=${formula%%/*}
    # One cache for the description and the download, so that both come from
    # the same snapshot of Homebrew, and one of its own, so that what it holds
    # afterwards is what was fetched.
    export HOMEBREW_CACHE="$work/cache-$formula"
    brew info --json=v2 --formula "$formula" >"$work/$formula.json"
    current=$(field "$formula" versions.stable)
    revision=$(field "$formula" revision)
    [ "$revision" = 0 ] || current=${current}_$revision
    [ "$version" = "$current" ] ||
        die "$formula $version is installed but Homebrew describes $current; upgrade it first"
    printf '\n%s %s (Homebrew %s)\n  source: %s\n  build recipe and patches: https://github.com/Homebrew/homebrew-core/blob/%s/%s\n' \
        "$2" "$version" "$formula" "$(field "$formula" urls.stable.url)" \
        "$(field "$formula" tap_git_head)" "$(field "$formula" ruby_source_path)" >>"$note"
    [ -n "$sources" ] || return 0
    brew fetch --build-from-source --formula "$formula" >&2
    n=0
    for f in "$work/cache-$formula"/downloads/*; do
        [ -f "$f" ] || continue
        base=$(basename "$f")
        cp "$f" "$sources/otr-source-$formula-$version-${base#*--}"
        n=$((n + 1))
    done
    [ "$n" -gt 0 ] || die "nothing was downloaded for $formula"
}

debian() {
    real=$(readlink -f "$1")
    # On a merged-/usr system the package may list the file without /usr.
    package=$({ dpkg-query -S "$real" 2>/dev/null || dpkg-query -S "${real#/usr}"; } | sed -n '1s/:.*//p')
    [ -n "$package" ] || die "no package owns $1"
    source=$(dpkg-query -W -f='${source:Package}' "$package")
    version=$(dpkg-query -W -f='${source:Version}' "$package")
    distro=$(. /etc/os-release && echo "$ID")
    case $distro in
    ubuntu) url=https://launchpad.net/ubuntu/+source/$source/$version ;;
    *) url=https://snapshot.debian.org/package/$source/$version/ ;;
    esac
    printf '\n%s %s (%s package %s)\n  source and patches: %s\n' \
        "$2" "$version" "$distro" "$source" "$url" >>"$note"
    [ -f "/usr/share/doc/$package/copyright" ] || die "$package has no copyright file"
    cp "/usr/share/doc/$package/copyright" "$docdir/LICENSE-$2-$distro-copyright.txt"
    [ -n "$sources" ] || return 0
    (cd "$sources" && apt-get source --download-only "$source=$version" >&2) ||
        die "cannot download the source of $source $version (are deb-src entries enabled?)"
}

for lib in "$libdir"/*; do
    name=$(basename "$lib")
    case $name in
    libotr[.-]*) project=libotr ;;
    libgcrypt[.-]*) project=libgcrypt ;;
    libgpg-error[.-]*) project=libgpg-error ;;
    libintl[.-]*) project=libintl ;;
    *) die "no license is known for $name" ;;
    esac
    [ -s "$licenses/$project/COPYING.LIB" ] || die "no license file for $name: $licenses/$project/COPYING.LIB"
    for f in "$licenses/$project"/*; do
        cp "$f" "$docdir/LICENSE-$project-$(basename "$f")"
    done
    origin=$(awk -v name="$name" '$1 == name { sub(/^[^ ]+ /, ""); print; exit }' "$origins")
    [ -n "$origin" ] || die "where $name was copied from is unknown"
    case $(uname -s) in
    Darwin) homebrew "$origin" "$project" ;;
    *) debian "$origin" "$project" ;;
    esac
done
cp "$note" "$docdir/LICENSE-OTR-LIBRARIES.txt"
chmod 644 "$docdir"/LICENSE-*
