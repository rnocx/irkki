#!/bin/sh
# Pack the Linux desktop build into an AppImage.
#
#   scripts/build-appimage.sh BINARY OUTPUT ARCH [LICENSE-FILE...]
#
# BINARY is the built irkki, OUTPUT the AppImage to write and ARCH x86_64 or
# aarch64. The OTR libraries it links are copied into the image and the binary
# is pointed at them (scripts/bundle-otr.sh), so it needs patchelf and the
# libraries on LD_LIBRARY_PATH, like the tarball build. Anything after ARCH is
# a license file to ship inside the image. The bundled libraries' own licenses
# are added to them. appimagetool is downloaded at a
# pinned version and checked against a pinned checksum first.
set -eu
if [ "$#" -lt 3 ]; then
    echo "usage: $0 BINARY OUTPUT ARCH [LICENSE-FILE...]" >&2
    exit 2
fi
binary=$1
output=$2
arch=$3
shift 3
root=$(cd "$(dirname "$0")/.." && pwd -P)
tool_version=1.9.1
case $arch in
x86_64) tool_sum=ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0 ;;
aarch64) tool_sum=f0837e7448a0c1e4e650a93bb3e85802546e60654ef287576f46c71c126a9158 ;;
*) echo "unsupported architecture: $arch" >&2; exit 2 ;;
esac
[ -f "$binary" ] || { echo "no such file: $binary" >&2; exit 1; }
id=local.irkki.irc
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
app=$work/Irkki.AppDir
mkdir -p "$app/usr/bin" "$app/usr/lib" "$app/usr/share/doc/irkki"

install -m 755 "$binary" "$app/usr/bin/irkki"
"$root/scripts/bundle-otr.sh" "$app/usr/bin/irkki" "$app/usr/lib" '$ORIGIN/../lib' "$app/usr/share/doc/irkki"

for size in 16 32 48 64 128 256 512; do
    dir=$app/usr/share/icons/hicolor/${size}x${size}/apps
    mkdir -p "$dir"
    install -m 644 "$root/packaging/icons/irkki-$size.png" "$dir/irkki.png"
done
install -m 644 "$root/packaging/icons/irkki-256.png" "$app/irkki.png"
install -m 644 "$root/packaging/icons/irkki-256.png" "$app/.DirIcon"
for f in "$@"; do install -m 644 "$f" "$app/usr/share/doc/irkki/"; done

cat >"$app/$id.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=Irkki
Comment=IRC client
Exec=irkki --gui
Icon=irkki
Terminal=false
Categories=Network;Chat;IRCClient;
StartupWMClass=$id
DESKTOP

# Started from a launcher there is no terminal and no arguments: open the
# window. From a shell, arguments are passed through and a bare run is the
# terminal client.
cat >"$app/AppRun" <<'RUN'
#!/bin/sh
here=$(dirname "$(readlink -f "$0")")
if [ "$#" -eq 0 ] && [ ! -t 0 ]; then
    set -- --gui
fi
exec "$here/usr/bin/irkki" "$@"
RUN
chmod 755 "$app/AppRun"

# The image must not reach outside itself for the libraries it bundles.
leaks=$(env -u LD_LIBRARY_PATH ldd "$app/usr/bin/irkki" | grep -E "libotr|libgcrypt|libgpg-error" | grep -vF -e "$app/usr/lib/" -e "$app/usr/bin/../lib/" || true)
if [ -n "$leaks" ]; then
    echo "AppDir still references libraries outside itself:" >&2
    echo "$leaks" >&2
    exit 1
fi

tool=$work/appimagetool
curl -fsSL -o "$tool" "https://github.com/AppImage/appimagetool/releases/download/$tool_version/appimagetool-$arch.AppImage"
echo "$tool_sum  $tool" | sha256sum -c - >/dev/null
chmod 755 "$tool"
# CI runners have no FUSE, so let the tool unpack itself and run from there.
ARCH=$arch APPIMAGE_EXTRACT_AND_RUN=1 "$tool" --no-appstream "$app" "$output"
chmod 755 "$output"
printf 'wrote %s\n' "$output"
