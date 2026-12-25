#!/bin/sh
# Copy the OTR shared libraries a binary links against next to it and point the
# binary at the copies, so the result runs without the build prefix or a
# package manager.
#
#   scripts/bundle-otr.sh BINARY LIBDIR RPATH DOCDIR
#
# RPATH is where the binary looks for LIBDIR once installed, written the way
# the platform's loader expects: '@executable_path/lib' on macOS,
# '$ORIGIN/lib' on Linux. Only the OTR chain is copied. System libraries, the
# C runtime and the desktop's GL and X11 stay where the host provides them.
# DOCDIR receives the copied libraries' licenses (scripts/otr-licenses.sh).
# On Linux this needs patchelf and the libraries on LD_LIBRARY_PATH.
set -eu
if [ "$#" -ne 4 ]; then
    echo "usage: $0 BINARY LIBDIR RPATH DOCDIR" >&2
    exit 2
fi
binary=$1
libdir=$2
rpath=$3
docdir=$4
[ -f "$binary" ] || { echo "no such file: $binary" >&2; exit 1; }
mkdir -p "$libdir"
libdir=$(cd "$libdir" && pwd -P)

todo=$(mktemp)
origins=$(mktemp)
trap 'rm -f "$todo" "$origins"' EXIT HUP INT TERM

# The libraries libotr pulls in. Anything else is the system's.
bundled() {
    case $(basename "$1") in
    libotr[.-]* | libgcrypt[.-]* | libgpg-error[.-]* | libintl[.-]*) return 0 ;;
    esac
    return 1
}

case $(uname -s) in
Darwin)
    # Rewrites one file's references to bundled libraries and returns the paths
    # it found, so the caller can copy and rewrite those in turn.
    refs() { otool -L "$1" | tail -n +2 | awk '{print $1}'; }
    fix() {
        for dep in $(refs "$1"); do
            bundled "$dep" || continue
            case $dep in @rpath/*) continue ;; esac
            name=$(basename "$dep")
            install_name_tool -change "$dep" "@rpath/$name" "$1"
            if [ ! -f "$libdir/$name" ]; then
                cp -L "$dep" "$libdir/$name"
                echo "$name $dep" >>"$origins"
                chmod u+w "$libdir/$name"
                install_name_tool -id "@rpath/$name" "$libdir/$name"
                echo "$libdir/$name" >>"$todo"
            fi
        done
    }
    fix "$binary"
    # The list grows as libraries are found; work through it until it is done.
    seen=0
    while [ "$(wc -l <"$todo" | tr -d ' ')" -gt "$seen" ]; do
        seen=$((seen + 1))
        fix "$(sed -n "${seen}p" "$todo")"
    done
    if ! otool -l "$binary" | grep -q "path $rpath "; then
        install_name_tool -add_rpath "$rpath" "$binary"
    fi
    # install_name_tool invalidates signatures, and arm64 refuses unsigned code.
    for f in $(cat "$todo") "$binary"; do
        codesign --force --sign - "$f" >/dev/null
    done
    ;;
Linux)
    command -v patchelf >/dev/null 2>&1 || { echo "patchelf is required" >&2; exit 1; }
    ldd "$binary" | awk '/=>/ && $3 ~ /^\// {print $3}' | while read -r dep; do
        bundled "$dep" || continue
        name=$(basename "$dep")
        cp -L "$dep" "$libdir/$name"
        echo "$name $dep" >>"$origins"
        chmod u+w "$libdir/$name"
        patchelf --set-rpath '$ORIGIN' "$libdir/$name"
    done
    patchelf --set-rpath "$rpath" "$binary"
    ;;
*)
    echo "bundling OTR libraries is not supported on $(uname -s)" >&2
    exit 1
    ;;
esac
"$(dirname "$0")/otr-licenses.sh" "$libdir" "$docdir" "$origins"
printf 'bundled %s into %s\n' "$(ls "$libdir" | wc -l | tr -d ' ') libraries" "$libdir"
