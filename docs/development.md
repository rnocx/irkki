# Development

## Build and test

Irkki requires Go 1.26 or newer and selects Go 1.26.12 through `go.mod` for patched release builds. Verify the toolchain used by the shell with:

```sh
go version
```

If Linux reports an older version, update the active Go installation or adjust `PATH` before running the commands below. Go versions older than 1.21 may report `invalid go version` for the module directive instead of the clearer minimum-version error.

Build the terminal client from a checkout. The default build excludes Gio even when CGO is enabled. Set `CGO_ENABLED=0` if you want a pure Go binary for cross-compiling.

```sh
go build -o irkki ./cmd/irkki
```

To leave out the browser client, its embedded assets and its HTTP server, use the `noweb` build tag.

```sh
go build -tags noweb -o irkki ./cmd/irkki
```

This keeps terminal features such as file sharing and paste review. Irkki omits `/web` from help and completion and handles it locally if typed. Rebuild without `noweb` to restore browser access. You can combine tags, for example `-tags gui,noweb` for desktop and terminal support without browser access.

To include both interfaces, enable CGO and use `-tags gui`. [Gio](https://gioui.org/doc/install) needs a C compiler and platform libraries.

- macOS uses the Xcode command line tools.
- Windows uses MSYS2/MinGW.
- On Debian or Ubuntu, install `gcc pkg-config libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev libvulkan-dev`.

```sh
go build -tags gui -o irkki ./cmd/irkki
./irkki --gui
```

The `ci` tag excludes desktop packages from repository-wide checks. Use it on headless systems when testing `./...`. Building just `./cmd/irkki` needs no special tag for terminal use.

```sh
go vet -tags ci ./...
go test -race -tags ci ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 -tags ci ./...
```

With the desktop dependencies installed, run `go test -race -tags gui ./cmd/irkki ./internal/gioui ./internal/session`. GitHub Actions checks both builds on macOS, Linux and Windows. A separate [release workflow](#releasing) runs when you push a version tag.

The official scripts have their own GitHub Actions workflow in `rnocx/irkki-scripts`. It checks that the script catalog matches the published Lua files.

The table in [commands.md](commands.md) is generated from the command registry. After you change the registry, run `UPDATE_README=1 go test ./internal/command` and commit the result.


## Build the web client

The terminal build embeds `internal/web/assets/chat.js` and `chat.css`. If those files are current, the normal Go build above includes the [web client](web.md) without a Node.js runtime. Start the resulting binary in terminal mode and follow [Start and sign in](web.md#start-and-sign-in).

After changing the Svelte or TypeScript sources in `webui/`, run these commands from the repository root with Node.js 22.13+ and npm. Include the rebuilt assets with the source changes.

```sh
(cd webui && npm ci && npm test && npm run check && npm run build)
go test -race -tags ci ./internal/web ./internal/webbridge ./internal/tui
go build -o dist/irkki-web ./cmd/irkki
./dist/irkki-web
```

Restart the terminal process to pick up a new binary. `/web restart` only recreates the listener inside the current process.

- `internal/tui/web*.go` owns the listener lifecycle, determines which buffers are visible and checks that actions still target the selected connection.
- `internal/webbridge` publishes snapshots with session-local identifiers and formats messages using the terminal palette.
- `internal/web` handles authentication, embedded assets and browser requests. Routes are relative to the application root, `/irkki/<port>/` on loopback HTTP and `/` on HTTPS. The WebSocket at `api/v1/live` announces revisions. The browser fetches the index and selected transcript at `api/v1/state`. The highlights view requests a separate limited set of messages.
- `webui/src` owns browser interaction and rendering. The client sends typed requests to `api/v1/action` and `api/v1/send`. Keep browser input out of the general terminal command dispatcher.

When testing changes, open channels with identical names on two networks. Check that selecting one loads only its messages, a stale target cannot send after a reconnect, and signing out leaves the terminal connected. Use a disposable network for send and moderation tests.

## Testing soju and ZNC

Put `soju`, `sojudb` and `znc` on your `PATH`. The live tests have been run with soju 0.11.1 (SQLite enabled) and ZNC 1.10.3. Run them as an ordinary user. Each test starts its own daemon with a temporary account, random password and loopback IRC peers. No saved bouncer account or external IRC network is needed.

```sh
go test -race -count=1 -tags gui,integration -run '^TestLiveBouncer$' -v \
  ./internal/session ./internal/tui ./internal/gioui
```

For a headless run, use `-tags integration` and omit `./internal/gioui`. To test one daemon, use `-run '^TestLiveBouncer$/^soju$'` or `-run '^TestLiveBouncer$/^znc$'`. Only the selected daemon needs to be installed. Keep `-count=1` to bypass Go's test cache after updating a daemon.

The session checks cover login, network discovery, roster updates, channel and private message isolation across two networks, outgoing messages, disconnect, replay after reconnect and stopping retries on a rejected password. They also add, rename and delete a soju network and refresh the list after deleting a network in ZNC. The terminal and desktop checks join a channel, receive a message and open `/networks` from the child. The desktop check adds the soju network through its editor.

The fixtures use plain TCP on loopback and ZNC's built-in channel buffer. The optional `znc.in/playback` module has separate simulated tests. Run `go test -race -run 'Playback|Replay' ./internal/core ./internal/session ./internal/tui` to check replay timestamps, persistence and duplicate suppression.

## Desktop client layers

`internal/gioui` draws the window and nothing else. Connections live in `internal/session`, which does not import Gio: a `Manager` owns the networks (direct IRC, soju and ZNC children, WeeChat Relay and Injected servers grouped per IRC server), folds events into `core.State`, and handles IRCv3 history and read markers, typing, ignore rules, the SQLite log, per-buffer flags and the saved layout. The window takes the manager lock while it draws, and goroutines reach shared state only through `Manager.Update`. The terminal client still drives `core.State` and `irc.Client` itself; it could adopt `internal/session` later. `internal/crashlog` and `internal/openurl` are small, toolkit-free helpers.

The sidebar lists a network only while `session.Network.Listed()` is true: it is connected, connecting or waiting to reconnect, or it hangs under a bouncer or relay that is. Offline saved profiles live in the Connections window. `UserDisconnect` (the `/disconnect` command, closing the Server buffer, the window's Disconnect button) is the user-action path; `Disconnect` is for internal restarts. See [gio-parity.md](https://github.com/rnocx/irkki/blob/main/docs/gio-parity.md#intentional-differences).

The `font_size` setting scales the whole interface (`internal/gioui/scale.go`): `frame` multiplies `gtx.Metric` by `size/14`, so write sizes in `dp` and `sp` as they should look at 14, and never read the setting in a widget. Text in the transcript is `chatSize` (14 sp), which comes out at the chosen size. Avoid sizes in raw pixels, apart from hairlines.

Settings are saved through one ordered queue (`saveQueue` in `internal/gioui/settings_store.go`): each change reads `config.toml`, changes a key and writes it back, so running them as separate goroutines could let an older value win. Tests that start a demo app wait for the queue to drain before their temporary directories go (`demoApp` registers that), and poll with generous deadlines instead of sleeping.

For screenshots, `IRKKI_GIO_DEMO=1` fills the window with sample networks that it never connects to, and `IRKKI_GIO_DEMO_BUFFER=#styles` (or `#general`, for grouped events) opens a buffer other than `#irkki`. `IRKKI_GIO_DEMO_CONFIG=1` makes demo mode read (never write) `config.toml`, so a throwaway config directory can show saved settings (set `HOME` to a temporary directory on macOS, where `XDG_CONFIG_HOME` is ignored, and `XDG_CONFIG_HOME` on Linux), and `IRKKI_GIO_DEMO_RECOVERY=1` shows the reconnect recovery bar. The demo networks carry sample latency data for `/netstatus`. Under Xvfb, `xdotool` can drive keys and clicks and `import -window root` captures the window.

The Connections window (`internal/gioui/connections.go` for the list and actions, `connform.go` for the form and its validation, `connsave.go` for autosave, `connview.go` for drawing) has no Save button. Each frame `autosaveStep` compares a signature of the form with the last one; 600 ms after the last change `flushForm` builds the profile, validates it (errors are shown inline and nothing is written), and `commitProfile` applies it and queues the write on `saveQueue`. A profile that is connected keeps running on its old settings: the new ones wait in `network.saved` and become `Profile` in `adoptSaved`, which `connectSaved` calls. Tests move the clock through `connectDialog.clock` and call `autosaveStep`. Demo mode opens the window with `IRKKI_GIO_DEMO_CONNECTIONS` (`1`, `new` or a profile id; the demo adds retrying, paused and offline profiles), `IRKKI_GIO_DEMO_CONNTAB` (0 to 4, or 5 for Networks), `IRKKI_GIO_DEMO_UPSTREAM` (`add`, `edit` or `remove`, the soju network dialogs), `IRKKI_GIO_DEMO_FILTER` and `IRKKI_GIO_DEMO_CONNERR`.

The desktop client watches `config.toml` (`internal/gioui/configwatch.go`). Every write this process makes goes through `core.saveConfigAt`, which calls the hook registered with `core.OnConfigWrite`; the watcher remembers a digest of the file, so our own saves never re-apply and a hand edit applies once. Tests call `checkConfig` directly instead of waiting for the poll.

Keys and focus: every control is a Tab stop (`internal/gioui/focus.go`). Draw a button with `App.clickable` (or `App.button`, `App.chip`, `App.check`, `App.field`, `App.area`, which do), so it is recorded and gets a focus ring. Where a `Flex` with a `Flexed` child holds controls, use `App.ordered`, because Gio draws the rigid children first. Draw a scrolling list of controls with `App.list`, and give a page that scrolls small items, so Tab can bring each control into view. A control that is only a picture gets `App.tooltip`. State that changes without an event must ask for a frame, as `otr.Watch` does for OTR sessions. Selected rows use `colors.Lit` and `colors.LitFg`, which `TestSelectionReadsInEveryBundledTheme` checks for contrast in every bundled theme. `realkeys_test.go` runs whole frames through a Gio `input.Router`, so key, focus and pointer behaviour goes through the same filters as in a window; under Xvfb the same can be checked with `xdotool` (type, Tab, click, drag, wheel).

On macOS Gio panics if a window is created while no display is awake (its display link cannot be created and the half-built view is released before it has a handle). `internal/gioui/display.go` therefore waits for `CGGetActiveDisplayList` to report a display before `app.Window` is touched, asks the system to wake it (`IOPMAssertionDeclareUserActivity`, `display_darwin.go`), and gives up with an error after 60 s. To check it on a Mac: run `pmset displaysleepnow`, start `irkki --gui` from a shell (or over SSH) while the display sleeps, and expect the log line `no active display; waiting…` and then the window once the display wakes, instead of a panic. Details and the upstream report draft are in [upstream/gio-displaylink-panic.md](https://github.com/rnocx/irkki/blob/main/docs/upstream/gio-displaylink-panic.md).

Gio has no window-icon API, so the launcher icon comes from the desktop entry (Linux, matched by the `local.irkki.irc` application ID) or the app bundle (macOS, `packaging/irkki.icns`).

## Optional OTR builds

The Lua OTR controller needs CGO and the system libotr. `-tags libotr` links it
for OTRv3. Cryptographic operations stay inside the client, with no helper
process. Standard CGO-free release archives remain unchanged.

On macOS:

```sh
brew install pkg-config libotr libgcrypt
CGO_ENABLED=1 go build -tags libotr -o irkki ./cmd/irkki
```

On Debian and Ubuntu the packages are `libotr5-dev libgcrypt20-dev pkg-config`.
The usual Gio dependencies above still apply for desktop builds. For a
terminal-only build with OTR, use `-tags libotr` with CGO enabled. For both interfaces, use `-tags 'gui libotr'`.

```sh
CGO_ENABLED=1 go test -race -tags 'ci libotr' ./internal/otr ./internal/irc ./internal/injected ./internal/script ./internal/scripthost ./internal/tui ./internal/session
```

The `otr` job in `.github/workflows/test.yml` runs the OTR-related packages with
`-tags 'ci libotr'` on Linux and macOS, then with libsignal as well.

Builds without libotr report OTR unavailable and retain the plaintext
guard for protected contacts. `scripts/release.sh` does not
produce OTR-enabled archives, but the release workflow does (below). See [OTR](otr.md) for session controls and limits.

## Optional Signal build

`-tags libsignal` adds Signal-protocol private messages next to OTR (see
[otr.md](otr.md#signal-protocol-optional-build)). It links Signal's libsignal,
which is AGPL-3.0, so a binary built this way is AGPL-3.0 as well. Default and
OTR builds are unaffected. You need git, rustup, protoc and cmake:

```sh
scripts/build-signal-deps.sh "$HOME/.local/irkki-signal"
P="$HOME/.local/irkki-signal"
CGO_ENABLED=1 CGO_CFLAGS="-I$P/include" CGO_LDFLAGS="-L$P/lib" go build -tags libsignal -o irkki ./cmd/irkki
```

The helper pins libsignal v0.109.1 and builds its static C library. The first
build downloads Rust crates and takes several minutes. Tests run the same
way with `-tags 'ci libsignal'`. The encrypted desktop release uses `-tags 'gui libotr libsignal'` with both native libraries installed.

## Version information

`/version` (and `irkki --version`) reports the release, the commit and when the binary was compiled. A release build sets the first and last:

```sh
go build -ldflags "-X github.com/rnocx/irkki/internal/version.Version=0.3.0 \
  -X github.com/rnocx/irkki/internal/version.BuildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ)" ./cmd/irkki
```

Without them a binary says it was built from source and names itself after the last release and its commit, such as `0.4.1-dev-f78841c`, with `+dirty` for uncommitted changes. This also works for a source tree unpacked from `git archive`. It shows the commit date in place of a compile time, because Go records none. `go run` is detected and reported as such. `/version -o` sends the line to the current conversation.

## Releasing

On GitHub, pushing the tag in step 1 starts the release workflow, which builds and publishes everything. Skip steps 2 and 3 in that case, and read [Releases with the desktop client](#releases-with-the-desktop-client) for what it produces. Steps 2 and 3 are the manual route. They give you terminal-only archives and work on any host.

1. Tag the commit: `git tag -s v0.3.0`, and push the tag.
2. Build from a clean checkout of that tag:

    ```sh
    scripts/release.sh 0.3.0
    ```

    This writes `irkki_0.3.0_<os>_<arch>.tar.gz` (`.zip` on Windows) and `SHA256SUMS-0.3.0` into `dist/`. It refuses to run if the tree is dirty or the tag isn't on the current commit (`ALLOW_DIRTY=1` overrides that for a trial build). Set `SOURCE_DATE_EPOCH` for a repeatable build time.

3. Publish the files in `dist/` as a release for the tag. The script never uploads, so the host can change.

    GitHub, with [`gh`](https://cli.github.com/):

    ```sh
    gh release create v0.3.0 --title v0.3.0 --notes-file notes.md \
      dist/irkki_0.3.0_*.tar.gz dist/irkki_0.3.0_*.zip dist/SHA256SUMS-0.3.0
    ```

### Releases with the desktop client

`scripts/release.sh` can't build the desktop client, because Gio needs cgo and cgo doesn't cross-compile. On GitHub, `.github/workflows/release.yml` covers that. Pushing a tag like `v0.3.0` runs it, and it attaches these files to a new release:

- `irkki_<version>_macos-universal.tar.gz` for the terminal on Apple silicon and Intel. The macOS packaging job combines the two Darwin executables from `scripts/release.sh` with `lipo` and compares each architecture with the original binary
- terminal and desktop archives for Linux (amd64 and arm64) and Windows (amd64). The desktop archives also support `irkki --gui`
- `irkki-desktop_<version>_macos-universal.dmg` and `irkki-desktop-otr_<version>_macos-universal.dmg`: one disk image per variant with a universal `Irkki.app` that runs on Apple silicon and Intel. `scripts/make-universal-dmg.sh` joins the arm64 and amd64 apps with `lipo`, including every bundled library, signs the result ad hoc and wraps it with `hdiutil`. The apps are not notarized, so macOS asks for confirmation the first time. Both disk images and the universal terminal archive require macOS 26.0 or later as of v0.2.1
- `irkki-desktop-otr_<version>_linux_<arch>` archives next to the plain Linux ones: the same OTR build with the libraries in `lib/`, found through `$ORIGIN`. They need the glibc of Ubuntu 24.04 or newer. Each also ships as `irkki-desktop-otr_<version>_linux_<arch>.AppImage` with OTRv3 and Signal in one file. `chmod +x` it and run it. Started from a launcher it opens the window, and from a shell it takes the usual arguments, so `./Irkki.AppImage --gui` opens the window and no arguments gives the terminal client. It needs FUSE 2 (`libfuse2` on Ubuntu 24.04) or `--appimage-extract-and-run`. `scripts/build-appimage.sh` makes it from a built binary, after the same libsignal build the tarball uses. Windows has no OTR build yet
- one [third-party source archive](#third-party-sources) for the LGPL libraries in the OTR builds
- one `SHA256SUMS-<version>` file for all of them

After publishing, the workflow asks [the Homebrew tap](https://github.com/rnocx/homebrew-irkki) to pick up the new version. That needs a repository secret named `HOMEBREW_TAP_TOKEN`: a fine-grained token limited to `rnocx/homebrew-irkki` with read and write access to Actions. Without it the tap updates on its own schedule, which GitHub often delays by hours.

`scripts/otr-licenses.sh`, run by `bundle-otr.sh`, puts each bundled library's license texts from `packaging/licenses` into the download as `LICENSE-*` files, with a note of the version and source. It fails the build if a bundled library has no license there, or if its version can't be traced to a Homebrew or Debian package. When a new library turns up in the bundle, add its upstream license under `packaging/licenses`.

Each macOS runner builds both desktop variants. The Intel runner uploads its two archives, then one Apple silicon runner builds both native apps, creates both universal disk images and packages the universal terminal archive. Only the universal archive and two disk images appear on the release page for macOS.

If GitHub reports that a hosted macOS runner never picked up the only unsuccessful job in a tag release, the retry workflow requests another attempt for that job and its dependents. It stops after three total attempts. Build and packaging errors or manual cancellations require inspection. A manual branch run builds both disk images without publishing.

The terminal-only archives stay because a desktop build on Linux links against libGL and X11, so it won't start on a server that lacks them, even for the terminal interface.

Published releases are available at [github.com/rnocx/irkki/releases](https://github.com/rnocx/irkki/releases).

## Third-party sources

To install Irkki, choose the application for your platform. You can skip the source archive.

To inspect or rebuild the shared libraries in an OTR download, open [the matching release](https://github.com/rnocx/irkki/releases) and download `irkki-third-party-sources_<version>.tar.gz`. Verify it against `SHA256SUMS-<version>`. The `linux/` folder holds Ubuntu source packages, including Debian packaging changes. The `macos/` folder holds Homebrew source archives, formulas and patches. If the architectures differ, choose the `amd64/` or `arm64/` subfolder for your build.

These versions apply to [Irkki v0.2.0’s source archive](https://github.com/rnocx/irkki/releases/download/v0.2.0/irkki-third-party-sources_0.2.0.tar.gz). For another build, check `LICENSE-OTR-LIBRARIES.txt` in the download.

| Library | Ubuntu source version | Homebrew upstream version | Shared library license |
| --- | --- | --- | --- |
| [libotr](https://otr.cypherpunks.ca/) | 4.1.1-5.1build1 | 4.1.1 | LGPL-2.1-only |
| [libgcrypt](https://gnupg.org/related_software/libgcrypt/) | 1.10.3-2ubuntu0.2 | 1.12.5 | LGPL-2.1-or-later |
| [libgpg-error](https://www.gnupg.org/related_software/libgpg-error/) | 1.47-3build2.1 | 1.62 | LGPL-2.1-or-later |
| [libintl from GNU gettext](https://www.gnu.org/software/gettext/) | Not bundled | 1.0 | LGPL-2.1-or-later |

The OTR builds also link [libsignal v0.109.1](https://github.com/signalapp/libsignal/tree/v0.109.1) under AGPL-3.0. Its source is separate from the LGPL bundle. See [Third-party notices](https://github.com/rnocx/irkki/blob/main/THIRD_PARTY_NOTICES.md#optional-otrv3-support) for attribution and licensing.

## Icon and installers

The icon is `packaging/irkki.svg`. After editing it, `go run packaging/mkicons.go` regenerates `packaging/icons/*.png`, `packaging/irkki.ico`, and `packaging/irkki.icns`. Then run `go generate ./cmd/irkki`, which turns the `.ico` into `cmd/irkki/rsrc_windows_amd64.syso`, the icon resource Windows executables carry (it needs network access the first time, to fetch `go-winres`). Commit the generated files. Gio has no window-icon API, so each platform gets its icon from its package: the `.syso` on Windows, `Irkki.icns` in `Irkki.app` on macOS, and the desktop entry plus hicolor icons on Linux.

`scripts/install.sh` (Linux, macOS) and `scripts/install.ps1` (Windows) build `irkki` with `-tags gui` and CGO enabled from a checkout, or take a finished binary with `--binary` / `-Binary`, and put it in place with the icon. `scripts/release.sh` builds with `CGO_ENABLED=0` so it can cross-compile, which leaves the Gio client out. Terminal-only release binaries print an error for `--gui`. Desktop-enabled builds choose the GUI when launched without a terminal, while app bundles explicitly launch with `--gui`.

On Linux and macOS, run [the desktop installer](getting-started.md#desktop-installer) as your regular user. `--system` selects `/usr/local` and, on macOS, `/Applications`. Only deployment and removal use elevated privileges. Build and sign as your regular user.

For custom installs, `--prefix DIR` places the CLI in `DIR/bin` and Linux desktop files under `DIR/share`. On macOS, `--apps DIR` alone stages just the bundle for release packaging. Supply both `--apps DIR` and `--prefix PREFIX` to link `PREFIX/bin/irkki` to `DIR/Irkki.app/Contents/MacOS/irkki-bin`. Repeat the same options with `--uninstall` to remove it. Custom directories cannot be combined with `--system`.

Run `scripts/test-install.sh` to check the installer with temporary files and a simulated `sudo`.

## Documentation site

The guides in `docs/` are also published at [rnocx.github.io/irkki](https://rnocx.github.io/irkki/), with the hand-written `docs/index.html` as its home page. It shares `docs/site.css` with the guides. `.github/workflows/pages.yml` rebuilds the site when a push to `main` changes the docs. To build it yourself, with Python 3.11 or newer:

```sh
python3 -m venv /tmp/irkki-docs
. /tmp/irkki-docs/bin/activate
pip install -r requirements-docs.txt
scripts/build-docs.sh /tmp/irkki-site/irkki
python3 -m http.server -d /tmp/irkki-site
```

Then open <http://localhost:8000/irkki/>. The build fails on a broken link or heading anchor between pages. A new guide needs an entry under `nav` in `mkdocs.yml`. Link to files that aren't published, such as `README.md`, by their full GitHub URL.

## Layout

| Path | Purpose |
| --- | --- |
| `cmd/irkki` | Entry point: terminal UI in terminals, desktop UI for desktop launches; explicit `--tui` / `--gui` overrides |
| `internal/version` | Release, commit and build time for `/version` |
| `internal/tui` | Terminal widgets, dialogs and commands |
| `internal/core` | Profiles, credentials, transport, unread and buffer state shared by both frontends |
| `internal/irc` | IRC engine: TLS, parser, roster, bounded and validated writes |
| `internal/relay` | WeeChat API WebSocket client |
| `internal/injected` | Injected backend |
| `internal/tunnel` | OpenSSH forwarding |
| `internal/share` | HTTPS uploads, paste splitting, PrivateBin |
| `internal/credentials` | OS keychain access |
| `internal/appearance` | Themes and fonts |
| `internal/script` | Lua scripting engine, shared by both frontends |
| `internal/scripthost` | The frontend-independent part of the scripting wiring: events, verdicts, `/script` parsing, approval text |
| `internal/gioui` | Desktop frontend, drawn with Gio |
| `internal/session` | Desktop connections: networks, history, read markers, saved layout (no toolkit) |
| `internal/wallpaper` | Reads the desktop wallpaper and samples an image's colours for the adaptive palette |

The module path is `github.com/rnocx/irkki`.

## Screenshots

To redraw every picture in `docs/screenshots` except the icon, run this on macOS:

```sh
./scripts/screenshots.sh
```

It needs Google Chrome (set `CHROME` if it is installed somewhere else) and opens no windows, so macOS asks for no screen permission. Run it after a change to anything the pictures show, then look at each file before committing it.

Neither set is a capture of a running client. `TestTerminalScreenshots` in `internal/tui` opens each view through the app's own code on a simulated screen, writes the cells out as HTML, and Chrome turns that into a PNG at twice the size. Fonts, colours and box lines in your terminal may differ from the picture. `TestDesktopScreenshots` in `internal/gioui` draws demo mode into an offscreen GPU surface at 1280 × 800, in the default theme and in Catppuccin Latte. Both tests skip unless `IRKKI_SHOTS` names an output directory, and both point `HOME` at a temporary directory so your config and logs stay out of the pictures.

The sample networks, people and messages are in `internal/showcase`. Change them there and both clients follow. The networks carry the names and addresses of public IRC networks, and nothing connects to them. Keep new chat lines in scripts the bundled fonts cover, since the desktop pictures are drawn without the installed fonts. To show a new view, add a scene to the list in `internal/tui/screenshot_test.go`.

## Feature showcase

Serve the static feature showcase from the repository root:

```sh
python3 -m http.server --bind 127.0.0.1 --directory docs 8000
```

Open `http://127.0.0.1:8000/`. The showcase uses HTML and CSS and needs no build step.
