# Embedded web client design and release plan

For current behavior, see the [web client guide](web.md), [listener configuration](configuration.md#web-access) and [build instructions](development.md#build-the-web-client).

This document keeps the original implementation stages and release checks for contributors. The terminal-hosted preview is implemented. The stages below describe the plan and acceptance criteria, not a record of completed deployment or release testing.

## Target workflow

A user starts Irkki in tmux on a VPS, runs `/web start`, and signs in from a browser. The browser shares the running client's networks and buffers. Disconnecting a browser leaves IRC connected. Quitting Irkki closes web access. The first release serves one Irkki user with multiple browser sessions.

## Scope and design decisions

- Ship a TUI-hosted server first. Keep the listener off by default and bind only to loopback. Support SSH forwarding and HTTPS through a reverse proxy. Defer direct public binding, autostart, desktop hosting and a headless daemon.
- Use Go HTTP handlers and embedded assets. Build a Svelte and TypeScript client with Vite at development time. Release binaries must work without Node, external assets or a separate web root. Preserve the existing Go-only build path with checked-in generated assets and a CI rebuild check.
- Keep network connections, credentials, scripts and history on the host. Share message content and read markers. Keep selection, focus, scroll position and drafts per client. Treat every authenticated browser as having access to the owner's ordinary conversations. Exclude encrypted conversations and sensitive local buffers until separately reviewed.
- Start with read-only access. Enable chat only after the authorization and synchronization tests pass. Defer file transfers, remote configuration, arbitrary commands and multi-user permissions.

## Delivery sequence

Use one reviewable change per stage. Run the tests listed in that stage before merging it, then keep them in the regression suite. Record the commit, platform, test results and any skipped cases in the review. A failed exit criterion blocks the next dependent stage.

| Stage | Deliverable | Earliest use |
| --- | --- | --- |
| 1 | Session bridge and baseline tests | In-process tests |
| 2 | Local server lifecycle | Local status and shutdown only |
| 3 | Authentication and revocation | Sign-in with no chat data |
| 4 | Read-only synchronization | Private read-only preview |
| 5 | Browser UI and restricted chat | Interactive desktop preview |
| 6 | Mobile and deployment verification | VPS beta |
| 7 | Release qualification | Opt-in distribution |

## 1. Establish the session boundary

1. Capture current behavior for incoming messages, outgoing echoes, read markers, buffer closure and reconnects before changing the TUI.
2. Define a small `internal/webbridge` interface for immutable snapshots, subscriptions and explicit actions against stable network and buffer IDs. Keep the wire types separate from `core.Profile`, internal network structs and raw relay responses.
3. Implement the first adapter in `internal/tui`. Copy the required state on the tview event loop. Serialize and write responses outside it. Use bounded queues and cancel pending requests during shutdown.
4. Keep a future adapter for `internal/session.Manager` possible. The Gio client already uses this manager. Starting another manager alongside the TUI would duplicate connection ownership.

**Test before adding HTTP.** Run the same fixtures with no subscriber, one subscriber and two subscribers. Change terminal focus while two clients view different buffers. Simulate a stalled reader and disconnect during a snapshot. Check that copied values stay immutable, no connection is opened, and events never expose profile secrets or protected content. Run the race detector.

**Exit criterion.** The terminal stays responsive and behaves identically with web access disabled. Slow subscribers can resynchronize without delaying IRC ingestion.

## 2. Add local controls and the server lifecycle

1. Add TOML defaults for `[web]` with `listen = "127.0.0.1"` and `port = 8080`. Require an explicit start. Reject unsupported addresses and invalid ports.
2. Register `/web start`, `stop`, `restart`, `status` and `help` in `internal/command`. Dispatch locally in the TUI before script handling and remote command fallback. Cover `/irkki web status` on WeeChat.
3. Own the listener, timeouts, cancellation and open connections in `internal/web`. Serve only a static placeholder in tests. Keep normal startup unavailable until authentication is ready. Integrate with TUI shutdown without waiting on the UI loop from that loop.

**Test now.** Check old configurations, no listener at startup, occupied ports, repeated starts and stops, partial startup failure, restart, and quitting with requests in flight. Confirm no management command reaches IRC, WeeChat, Injected or a script. Check the actual bound address and successful port reuse.

**Exit criterion.** Starting or stopping the server never changes IRC connectivity. No unauthenticated route can return session data.

## 3. Authenticate the owner and manage browser sessions

1. Add a masked local `/web password` prompt. Store an Argon2id verifier with a random salt and parameters through the existing credential facilities. Fail closed if storage is locked or unconfigured. Never accept passwords as slash-command arguments.
2. Add login, logout, `/web sessions` and `/web revoke <id|all>`. Use random opaque session tokens, in-memory server records, idle and absolute expiry, rate limits and bounded concurrent password checks. Display only non-secret session identifiers.
3. Use HttpOnly, SameSite cookies and Secure cookies for HTTPS. Separate the explicit HTTP loopback mode for SSH tunnels. Validate the expected Host and exact Origin, protect state changes against CSRF and ignore untrusted forwarded headers.
4. Invalidate sessions and close their streams on logout, expiry, revocation, password change or server stop. Defer one-time tokens and MFA.

**Test before exposing buffers.** Use a fake clock and authenticated HTTP fixtures. Exercise invalid credentials, throttling, missing and forged cookies, cross-origin requests, locked storage, password rotation and revoking one of two clients. Inspect logs, command history and configuration for secrets. Repeat stream revocation tests once WebSockets exist.

**Exit criterion.** Only login and required static assets are public. An expired or revoked session cannot regain access by reconnecting.

## 4. Synchronize read-only state

1. Provide versioned endpoints for networks, buffers, paged scrollback and members. Reuse existing history rules, including disabled local logging. Bound page sizes and filter sensitive fields at the bridge.
2. Authenticate the WebSocket upgrade and validate Origin. Pair the initial snapshot with a sequence cursor. Replay later events in order. On a gap, stale generation or queue overflow, request a fresh snapshot. Never silently skip messages.
3. Deliver messages, topic changes, membership, unread counts, renames, removals and connection status. Keep initial loading and background tabs from marking anything read.

**Test now.** Inject traffic during snapshot creation. Disconnect mid-burst, replay duplicate events, rename and close a buffer, then reconnect. Test identical channel names on two networks, a paused consumer, oversized frames and revocation of a live socket. Compare the resulting state with the terminal using the backend matrix below.

**Exit criterion.** Two independent clients converge on the same transcript after recovery with no duplicates, stale queries or cross-network leakage.

## 5. Build the browser UI and enable chat

1. Use the Catppuccin Mocha mockup as the visual reference. Implement sign-in, a network tree, channel topic, transcript, member list, search and composer. Show offline, reconnecting and expired-session states.
2. Render IRC formatting as safe text and styled spans. Preserve spaces, block characters, colours and line height. Keep private responses out of browser caches and clear session state at logout.
3. Add typed actions for sending text, actions, joining, parting, opening a query and marking read. Validate current target identity, membership and permissions on every request. Use the existing backend-specific chat paths. Never forward browser input to the general command dispatcher.
4. Reconcile optimistic sends with server echoes. Reject stale targets and show uncertain delivery after disconnect without automatically resending. Advance shared read markers only when an active client reaches the newest visible message.

**Test before enabling writes.** Cover rejected actions with direct API tests, including malformed targets, line breaks, command-like text on relay backends, disabled uploads and script commands. Confirm rejected input produces no upstream traffic. Test escaped markup, unsafe links, UTF-8 splitting, long-message confirmation, simultaneous sends, independent drafts and read markers. Compare live and replayed art visually at multiple zoom levels.

**Exit criterion.** Each accepted send reaches the intended target once and appears once per client. Changing the browser's selection cannot redirect terminal input. A browser cannot operate the host, change credentials or run scripts.

## 6. Verify mobile and VPS operation

1. Add narrow-screen drawers, touch navigation, keyboard-aware composition and scroll anchoring. Preserve drafts during rotation and temporary disconnects. Keep notifications opt-in.
2. Document two deployment paths. Test an SSH tunnel to loopback first. Then test a dedicated HTTPS hostname behind Caddy with an explicit allowed origin and trusted proxy address. Include recovery instructions for a forgotten password and a local emergency stop.
3. Run a private beta with the TUI in tmux, a desktop browser and a phone. Keep the IRC connection alive while browsers sleep, reconnect and sign out independently.

**Test before beta sign-off.** Exercise desktop Chrome and Firefox, Safari on iOS and Chrome on Android. Check 390 px and 1366 px layouts, keyboard-only navigation, focus, long nicks, wide art and the on-screen keyboard. Verify HTTPS cookie flags, forwarded header handling, WebSocket upgrade, proxy restart and inability to reach the backend port externally.

**Exit criterion.** Both documented deployment paths work from a clean configuration. Closing a tab preserves the host session. Stopping web access disconnects every browser while the TUI remains usable.

## 7. Qualify the release

1. Add browser end-to-end tests, locked frontend builds and an embedded-asset freshness check to CI. Extend the WeeChat workflow path filters to cover bridge and web changes. Keep the default terminal build independent of Gio.
2. Repeat the backend matrix on release binaries. Run a proposed 24-hour soak with two active browsers, a throttled reader and repeated network interruptions. Compare heap, goroutines, descriptors, message latency and disabled-mode overhead with the stage 1 baseline. Investigate sustained growth or unexplained regressions.
3. Document setup, trust boundaries, commands, limitations and rollback in the user guide and release notes. Review authentication, data filtering, browser rendering and action authorization before shipping.

**Test at release candidate time.** Run the repository's existing platform matrix on Linux, macOS and Windows, including configured GUI and optional encryption jobs. Launch packaged builds without Node or the source tree. Verify the default install opens no port. Repeat password rotation, live revocation and graceful shutdown.

**Exit criterion.** Required jobs and manual deployment checks pass, no unresolved access-control or message-loss failures remain, and the release owner has recorded platform results. If a gate fails, hold the web feature out of the release. For a running installation, use `/web stop`, remove the proxy route and verify the listener is gone.

## Backend regression matrix

Use deterministic fixtures at stage 1, rerun the read paths at stage 4, add writes at stage 5 and repeat against controlled test accounts during stages 6 and 7. Never use personal chat logs in CI.

| Backend | Read and recovery checks | Write and read-marker checks |
| --- | --- | --- |
| Direct IRC | Live traffic, reconnect, SQLite history enabled and disabled, identical channel names | Local echo with and without server echo, multibyte messages, ACTION and markers |
| soju | Child network discovery, removal, replay and reattachment | Correct child target, no extra upstream connection, synchronized markers where supported |
| ZNC | Network selection, playback boundaries and duplicate suppression | Route replies to the selected network and reconcile echoes |
| WeeChat API relay | Live versus stored MOTD, whitespace, IRC art, buffer rename and closure | Literal chat stays chat, remote commands remain blocked, read state follows buffer clicks |
| Injected API | Closed private buffers stay closed, replay preserves art, source labels stay out of chat text | Group and query routing, single echo, reconnect during send |

## Repeatable checks

After each Go change, run the focused package tests for the changed code. From stage 1 onward include the bridge, adding the server package once it exists. Run the full suite before merging each stage that changes shared behavior.

```sh
go test -race -tags ci ./internal/command ./internal/core ./internal/tui ./internal/session ./internal/webbridge ./internal/web
go test -race -tags ci ./...
go vet -tags ci ./...
go build -o "${TMPDIR:-/tmp}/irkki-web-check" ./cmd/irkki
git diff --check
```

Use a writable temporary directory for the build output. Follow `.github/workflows/test.yml` for the separate GUI, vulnerability and optional library jobs. Record browser versions, viewport sizes, backend versions and redacted screenshots for manual checks. These are planned tests. This proposal does not claim implementation results.
