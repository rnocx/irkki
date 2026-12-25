#!/bin/sh
# Redraws the pictures in docs/screenshots from the current code.
#
# Both sets come from tests that draw the app into a file, so no window or
# server is involved and nothing is read from your own config. The desktop
# pictures need macOS or Linux with a GPU that Gio can use. The terminal pages
# are turned into PNG files by headless Chrome and use the Menlo font, so run
# this on macOS to get the pictures that are checked in. Set CHROME if the
# browser is somewhere else.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
chrome=${CHROME:-/Applications/Google Chrome.app/Contents/MacOS/Google Chrome}
if [ ! -x "$chrome" ]; then
	echo "screenshots.sh: Chrome not found at $chrome; set CHROME" >&2
	exit 1
fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

cd "$root"
IRKKI_SHOTS="$work" go test ./internal/gioui -run '^TestDesktopScreenshots$' -count=1
IRKKI_SHOTS="$work" go test -tags ci ./internal/tui -run '^TestTerminalScreenshots$' -count=1

while read -r name width height; do
	"$chrome" --headless --disable-gpu --hide-scrollbars --no-first-run \
		--user-data-dir="$work/chrome" --force-device-scale-factor=2 \
		--window-size="$width,$height" --screenshot="$work/$name.png" \
		"file://$work/$name.html" >/dev/null 2>&1
done <"$work/sizes.txt"

cp "$work"/*.png docs/screenshots/
echo "screenshots.sh: wrote $(ls "$work"/*.png | wc -l | tr -d ' ') files to docs/screenshots"
