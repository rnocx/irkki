#!/bin/sh
# Exercise both installers without writing to system directories.
set -eu
cd "$(dirname "$0")/.."
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
export HOME="$root/home with spaces" PATH="$root/tools:$PATH" LOG="$root/log"
mkdir -p "$root/tools"
printf '#!/bin/sh\necho "$@"\n' > "$root/client"
printf '#!/bin/sh\nexit 0\n' > "$root/tools/codesign"
printf '#!/bin/sh\necho "${TEST_UID:-501}"\n' > "$root/tools/id"
cat > "$root/tools/sudo" <<'STUB'
#!/bin/sh
for arg do
	case $arg in /usr/local*|/Applications*) exit 1 ;; esac
done
echo "sudo $*" >> "$LOG"
exec "$@"
STUB
cat > "$root/tools/go" <<'STUB'
#!/bin/sh
echo "$1" >> "$LOG"
while [ "$1" != -o ]; do shift; done
cp "$HOME/../client" "$2"
STUB
chmod +x "$root/tools/"*
installer=scripts/install.sh
bin=$HOME/.local/bin/irkki
app=$HOME/Applications/Irkki.app
desktop=$HOME/.local/share/applications/local.irkki.irc.desktop

export IRKKI_INSTALL_OS=Darwin
"$installer" --binary "$root/client" --apps "$root/staging"
test -x "$root/staging/Irkki.app/Contents/MacOS/Irkki"
test ! -L "$bin"
"$installer" --binary "$root/client"
"$installer" --binary "$root/client"
test "$(readlink "$bin")" = "$app/Contents/MacOS/irkki-bin"
test "$("$bin" --version)" = "--version"
test "$("$app/Contents/MacOS/Irkki" --version)" = "--gui --version"
"$installer" --uninstall
test ! -L "$bin"
test ! -e "$app"
"$installer" --binary "$root/client"
rm "$bin"
echo other > "$bin"
if "$installer" --binary "$root/client"; then exit 1; fi
"$installer" --uninstall
test "$(cat "$bin")" = other
rm "$bin"

export IRKKI_INSTALL_OS=Linux
"$installer" --binary "$root/client"
test -x "$bin"
grep -Fq "Exec=\"$bin\" --gui" "$desktop"
"$installer" --uninstall
test ! -e "$bin"
test ! -e "$desktop"
if TEST_UID=0 "$installer"; then exit 1; fi
if "$installer" --system --prefix "$root/custom"; then exit 1; fi
test ! -e "$LOG"

# Redirect system destinations into the fixture even if the script skips sudo.
mkdir -p "$root/scripts"
ln -s "$PWD/packaging" "$root/packaging"
installer=$root/scripts/install.sh
sed -e 's|^\([[:space:]]*prefix=\)/usr/local$|\1"$HOME/usr/local"|' \
    -e 's|^\([[:space:]]*apps=\)/Applications$|\1"$HOME/System/Applications"|' \
    scripts/install.sh > "$installer"
grep -Fq 'prefix="$HOME/usr/local"' "$installer"
grep -Fq 'apps="$HOME/System/Applications"' "$installer"
chmod +x "$installer"
bin=$HOME/usr/local/bin/irkki
app=$HOME/System/Applications/Irkki.app
for os in Linux Darwin; do
	export IRKKI_INSTALL_OS=$os
	: > "$LOG"
	"$installer" --system
	test "$(head -1 "$LOG")" = build
	test -x "$bin"
	if [ "$os" = Darwin ]; then
		test "$(readlink "$bin")" = "$app/Contents/MacOS/irkki-bin"
		grep -Fq "sudo ln -s $app/Contents/MacOS/irkki-bin $bin" "$LOG"
	else
		grep -F 'sudo install -m 755 ' "$LOG" | grep -Fq " $bin"
	fi
	"$installer" --system --uninstall
	grep -Fq "sudo rm -f $bin" "$LOG"
	test ! -e "$app"
	test ! -e "$bin"
	test ! -L "$bin"
done
