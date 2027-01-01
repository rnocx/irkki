#!/bin/sh
# Install Irkki with a desktop launcher on Linux or macOS.
#
#   scripts/install.sh [--system] [--binary PATH] [--prefix DIR] [--apps DIR] [--uninstall]
#
# Without --binary it builds ./cmd/irkki from this checkout, which needs Go
# and the Gio build dependencies (a C compiler, and on Linux the OpenGL and X11
# or Wayland development packages).
#
# Run as your regular user. The CLI goes in ~/.local/bin. Linux launchers
# go under ~/.local/share and macOS installs ~/Applications/Irkki.app.
# --system uses /usr/local and /Applications, with sudo for installation.
# --prefix changes the CLI and Linux launcher prefix. On macOS, --apps
# alone packages just the app. Add --prefix to also create the CLI link.
# --system cannot be combined with either custom directory.
#
# On macOS, set SIGN_IDENTITY to a Developer ID Application identity to sign the
# app with the hardened runtime. Otherwise it is signed ad hoc.
#
# --uninstall removes what this script installed.
set -eu

binary=
prefix=
apps=
system=0
uninstall=0
while [ $# -gt 0 ]; do
	case $1 in
	--system) system=1; shift ;;
	--binary) binary=${2:?--binary needs a path}; shift 2 ;;
	--prefix) prefix=${2:?--prefix needs a directory}; shift 2 ;;
	--apps) apps=${2:?--apps needs a directory}; shift 2 ;;
	--uninstall) uninstall=1; shift ;;
	-h | --help) sed -n '2,/^set -eu$/p' "$0" | sed '$d; s/^# \{0,1\}//'; exit 0 ;;
	*) echo "unknown option: $1" >&2; exit 2 ;;
	esac
done

# A relative --binary means relative to where the user is, so settle it before
# moving to the repository.
case $binary in '' | /*) ;; *) binary=$PWD/$binary ;; esac
cd "$(dirname "$0")/.."
os=${IRKKI_INSTALL_OS:-$(uname -s)}
id=local.irkki.irc

uid=$(id -u)
link_cli=1
if [ "$system" = 1 ]; then
	if [ -n "$prefix" ] || [ -n "$apps" ]; then
		echo "--system cannot be combined with --prefix or --apps" >&2
		exit 2
	fi
	prefix=/usr/local
	apps=/Applications
elif [ -n "$apps" ] && [ -z "$prefix" ]; then
	# Release builds stage a standalone bundle with --apps.
	link_cli=0
fi
prefix=${prefix:-"$HOME/.local"}
apps=${apps:-"$HOME/Applications"}
case $apps in /*) ;; *) apps=$PWD/$apps ;; esac
bin=$prefix/bin/irkki

deploy() {
	if [ "$system" = 1 ] && [ "$uid" != 0 ]; then
		sudo "$@"
	else
		"$@"
	fi
}

install_linux() {
	share=$prefix/share
	desktop=$share/applications/$id.desktop
	if [ "$uninstall" = 1 ]; then
		deploy rm -f "$bin" "$desktop" "$share"/icons/hicolor/*/apps/irkki.png
	else
		deploy mkdir -p "$prefix/bin" "$share/applications"
		deploy install -m 755 "$1" "$bin"
		for size in 16 32 48 64 128 256 512; do
			dir=$share/icons/hicolor/${size}x${size}/apps
			deploy mkdir -p "$dir"
			deploy install -m 644 "packaging/icons/irkki-$size.png" "$dir/irkki.png"
		done
		cat >"$work/irkki.desktop" <<DESKTOP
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
		deploy install -m 644 "$work/irkki.desktop" "$desktop"
	fi
	command -v gtk-update-icon-cache >/dev/null 2>&1 && deploy gtk-update-icon-cache -q -t "$share/icons/hicolor" 2>/dev/null || true
	command -v update-desktop-database >/dev/null 2>&1 && deploy update-desktop-database -q "$share/applications" 2>/dev/null || true
}

install_macos() {
	dest=$apps/Irkki.app
	target_bin=$dest/Contents/MacOS/irkki-bin
	if [ "$uninstall" = 1 ]; then
		if [ "$link_cli" = 1 ] && [ -L "$bin" ] && [ "$(readlink "$bin")" = "$target_bin" ]; then
			deploy rm -f "$bin"
		fi
		deploy rm -rf "$dest"
		echo "removed $dest"
		return
	fi
	if [ "$link_cli" = 1 ] && { [ -e "$bin" ] || [ -L "$bin" ]; }; then
		if [ ! -L "$bin" ] || [ "$(readlink "$bin")" != "$target_bin" ]; then
			echo "move the existing $bin before installing the Irkki CLI link" >&2
			exit 1
		fi
	fi
	app=$work/Irkki.app
	version=$(git describe --tags --always 2>/dev/null | sed 's/^v//' || true)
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
	deploy mkdir -p "$apps"
	deploy rm -rf "$dest"
	deploy cp -R "$app" "$dest"
	echo "installed $dest"
	if [ "$link_cli" = 1 ] && [ ! -L "$bin" ]; then
		deploy mkdir -p "$prefix/bin"
		deploy ln -s "$target_bin" "$bin"
	fi
}

case $os in
Linux) target=linux ;;
Darwin) target=macos; export MACOSX_DEPLOYMENT_TARGET="${MACOSX_DEPLOYMENT_TARGET:-26.0}" ;;
*) echo "unsupported system: $os (on Windows use scripts/install.ps1)" >&2; exit 1 ;;
esac

if [ "$uninstall" = 1 ]; then
	"install_$target" ""
	if [ "$target" = linux ]; then echo "removed Irkki from $prefix"; fi
	exit 0
fi

if [ -z "$binary" ] && [ "$uid" = 0 ]; then
	echo "Refusing to build as root. Run scripts/install.sh --system as a regular user or pass --binary PATH." >&2
	exit 1
fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
if [ -z "$binary" ]; then
	command -v go >/dev/null 2>&1 || { echo "Go is not installed. Install it, or pass --binary PATH." >&2; exit 1; }
	version=$(git describe --tags --always 2>/dev/null | sed 's/^v//' || true)
	built=$(date -u +%Y-%m-%dT%H:%M:%SZ)
	pkg=github.com/rnocx/irkki
	echo "building irkki with desktop support"
	CGO_ENABLED=1 go build -tags gui -trimpath -ldflags "-s -w -X $pkg/internal/version.Version=${version:-dev} -X $pkg/internal/version.BuildDate=$built" -o "$work/irkki" ./cmd/irkki
	binary=$work/irkki
fi
[ -f "$binary" ] || { echo "no such file: $binary" >&2; exit 1; }
# A release desktop build for Linux loads libotr from the lib folder beside it,
# so a copy of the file alone wouldn't start.
if [ "$target" = linux ] && ls "$(dirname "$binary")"/lib/libotr.* >/dev/null 2>&1; then
	echo "$binary needs the lib folder beside it. Keep the folder whole and link to it instead." >&2
	exit 1
fi

"install_$target" "$binary"
if [ "$target" = linux ] || [ "$link_cli" = 1 ]; then
	echo "installed $bin"
	case ":$PATH:" in *":$prefix/bin:"*) ;; *) echo "note: $prefix/bin is not on your PATH" ;; esac
fi
