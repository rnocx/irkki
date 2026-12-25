#!/bin/sh
# Merge an arm64 and an x86_64 Irkki.app into one universal app and wrap it in a
# disk image.
#
#   scripts/make-universal-dmg.sh ARM64_APP AMD64_APP OUTPUT.dmg [EXTRA_FILE...]
#
# Both apps must come from the same source and carry the same bundled
# libraries, as scripts/bundle-otr.sh leaves them. The arm64 app is the base.
# Its main binary and every library in Contents/Frameworks are replaced by the
# two architectures joined with lipo, then the app is signed ad hoc again
# because lipo and install_name_tool invalidate signatures. Extra files, such as
# license texts, are copied next to the app inside the image.
set -eu
if [ "$#" -lt 3 ]; then
    echo "usage: $0 ARM64_APP AMD64_APP OUTPUT.dmg [EXTRA_FILE...]" >&2
    exit 2
fi
arm=$1
amd=$2
out=$3
shift 3

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
stage=$work/stage
mkdir -p "$stage"
ditto "$arm" "$stage/Irkki.app"
app=$stage/Irkki.app/Contents

# Everything that has to be joined: the main binary and the bundled libraries.
join() {
    rel=$1
    [ -f "$amd/Contents/$rel" ] || { echo "missing in the x86_64 app: $rel" >&2; exit 1; }
    lipo -create "$arm/Contents/$rel" "$amd/Contents/$rel" -output "$app/$rel"
    archs=$(lipo -archs "$app/$rel")
    for want in arm64 x86_64; do
        case " $archs " in
        *" $want "*) ;;
        *) echo "$rel is not universal: $archs" >&2; exit 1 ;;
        esac
    done
}
join MacOS/irkki-bin
if [ -d "$arm/Contents/Frameworks" ]; then
    # The two apps must bundle the same set of libraries.
    a=$(cd "$arm/Contents/Frameworks" && ls)
    b=$(cd "$amd/Contents/Frameworks" && ls)
    [ "$a" = "$b" ] || { echo "the apps bundle different libraries:" >&2; echo "$a" >&2; echo "--" >&2; echo "$b" >&2; exit 1; }
    for f in $a; do join "Frameworks/$f"; done
fi

# The two builds may have bundled different library versions. Then the x86_64
# note goes in beside the arm64 one, in the app and in the image.
notes=LICENSE-OTR-LIBRARIES.txt
if [ -f "$amd/Contents/Resources/$notes" ] && ! cmp -s "$arm/Contents/Resources/$notes" "$amd/Contents/Resources/$notes"; then
    cp "$amd/Contents/Resources/$notes" "$app/Resources/LICENSE-OTR-LIBRARIES-x86_64.txt"
    cp "$amd/Contents/Resources/$notes" "$stage/LICENSE-OTR-LIBRARIES-x86_64.txt"
fi

codesign --force --deep --sign - "$stage/Irkki.app"
codesign --verify --deep --strict "$stage/Irkki.app"

for f in "$@"; do cp "$f" "$stage/"; done
ln -s /Applications "$stage/Applications"

rm -f "$out"
hdiutil create -volname Irkki -srcfolder "$stage" -ov -format UDZO "$out" >/dev/null
echo "wrote $out"
