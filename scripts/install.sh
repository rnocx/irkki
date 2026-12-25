#!/bin/sh
# Install Irkki with a desktop launcher on Linux or macOS.
#
#   scripts/install.sh [--binary PATH] [--prefix DIR] [--apps DIR] [--uninstall]
#
# Without --binary it builds ./cmd/irkki from this checkout, which needs Go
# and the Gio build dependencies (a C compiler, and on Linux the OpenGL and X11
# or Wayland development packages).
#
# Linux:  <prefix>/bin/irkki, a desktop entry and the icon under
#         <prefix>/share. The prefix defaults to ~/.local.
# macOS:  Irkki.app in --apps (default ~/Applications).
#
# Both launchers start the binary with --gui. On Linux, running irkki in a
# terminal still opens the terminal client unless you pass --gui.
#
# On macOS, set SIGN_IDENTITY to a Developer ID Application identity to sign the
# app with the hardened runtime. Otherwise it is signed ad hoc.
#
# --uninstall removes what this script installed.
set -eu

binary=
prefix=${HOME}/.local
apps=${HOME}/Applications
uninstall=0
while [ $# -gt 0 ]; do
	case $1 in
	--binary) binary=${2:?--binary needs a path}; shift 2 ;;
	--prefix) prefix=${2:?--prefix needs a directory}; shift 2 ;;
	--apps) apps=${2:?--apps needs a directory}; shift 2 ;;
	--uninstall) uninstall=1; shift ;;
	-h | --help) sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
	*) echo "unknown option: $1" >&2; exit 2 ;;
	esac
done

cd "$(dirname "$0")/.."
os=${IRKKI_INSTALL_OS:-$(uname -s)}
id=local.irkki.irc

install_linux() {
	bin=$prefix/bin/irkki
	share=$prefix/share
	desktop=$share/applications/$id.desktop
	if [ "$uninstall" = 1 ]; then
		rm -f "$bin" "$desktop" "$share"/icons/hicolor/*/apps/irkki.png
	else
		mkdir -p "$prefix/bin" "$share/applications"
		install -m 755 "$1" "$bin"
		for size in 16 32 48 64 128 256 512; do
			dir=$share/icons/hicolor/${size}x${size}/apps
			mkdir -p "$dir"
			install -m 644 "packaging/icons/irkki-$size.png" "$dir/irkki.png"
		done
		cat >"$desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=Irkki
Comment=IRC client
Exec="$bin" --gui
Icon=irkki
Terminal=false
Categories=Network;Chat;IRCClient;
StartupWMClass=$id
DESKTOP
	fi
	command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t "$share/icons/hicolor" 2>/dev/null || true
	command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q "$share/applications" 2>/dev/null || true
	if [ "$uninstall" = 1 ]; then
		echo "removed Irkki from $prefix"
	else
		echo "installed $bin"
		case ":$PATH:" in *":$prefix/bin:"*) ;; *) echo "note: $prefix/bin is not on your PATH" ;; esac
	fi
}

install_macos() {
	app=$apps/Irkki.app
	if [ "$uninstall" = 1 ]; then
		rm -rf "$app"
		echo "removed $app"
		return
	fi
	version=$(git describe --tags --always 2>/dev/null | sed 's/^v//' || true)
	rm -rf "$app"
	mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
	install -m 755 "$1" "$app/Contents/MacOS/irkki-bin"
	cat >"$app/Contents/MacOS/Irkki" <<'LAUNCHER'
#!/bin/sh
for argument do
 case "$argument" in
 --tui|--tui=*|-tui|-tui=*|--gui|--gui=*|-gui|-gui=*)
  exec "$(dirname "$0")/irkki-bin" "$@"
  ;;
 esac
done
exec "$(dirname "$0")/irkki-bin" --gui "$@"
LAUNCHER
	chmod 755 "$app/Contents/MacOS/Irkki"
	install -m 644 packaging/irkki.icns "$app/Contents/Resources/Irkki.icns"
	cat >"$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Irkki</string>
	<key>CFBundleDisplayName</key><string>Irkki</string>
	<key>CFBundleIdentifier</key><string>$id</string>
	<key>CFBundleExecutable</key><string>Irkki</string>
	<key>CFBundleIconFile</key><string>Irkki</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>${version:-0}</string>
	<key>LSApplicationCategoryType</key><string>public.app-category.social-networking</string>
	<key>LSMinimumSystemVersion</key><string>${MACOSX_DEPLOYMENT_TARGET:-26.0}</string>
	<key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST
	if [ -n "${SIGN_IDENTITY:-}" ]; then
		codesign --force --deep --timestamp --options runtime --sign "$SIGN_IDENTITY" "$app"
		codesign --verify --deep --strict "$app"
	else
		command -v codesign >/dev/null 2>&1 && codesign --force --deep --sign - "$app" >/dev/null 2>&1 || true
	fi
	echo "installed $app"
}

case $os in
Linux) target=linux ;;
Darwin) target=macos; export MACOSX_DEPLOYMENT_TARGET="${MACOSX_DEPLOYMENT_TARGET:-26.0}" ;;
*) echo "unsupported system: $os (on Windows use scripts/install.ps1)" >&2; exit 1 ;;
esac

if [ "$uninstall" = 1 ]; then
	"install_$target" ""
	exit 0
fi

work=
if [ -z "$binary" ]; then
	command -v go >/dev/null 2>&1 || { echo "Go is not installed. Install it, or pass --binary PATH." >&2; exit 1; }
	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
	version=$(git describe --tags --always 2>/dev/null | sed 's/^v//' || true)
	built=$(date -u +%Y-%m-%dT%H:%M:%SZ)
	pkg=github.com/rnocx/irkki
	echo "building irkki with desktop support"
	CGO_ENABLED=1 go build -tags gui -trimpath -ldflags "-s -w -X $pkg/internal/version.Version=${version:-dev} -X $pkg/internal/version.BuildDate=$built" -o "$work/irkki" ./cmd/irkki
	binary=$work/irkki
fi
[ -f "$binary" ] || { echo "no such file: $binary" >&2; exit 1; }

"install_$target" "$binary"
