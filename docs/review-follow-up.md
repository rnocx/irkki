# Review follow-up, 2026-11-17

Status of the actionable findings in `REVIEW_NOTES.md`, following the persistence fixes from `CODEBASE_REVIEW.md`. The original reports are preserved.

| Item | Resolution |
| --- | --- |
| 1. Per-event full redraws | Network events update state immediately and share a pending frame at about 30 FPS. Unchanged selected transcripts are reused; changed transcripts reuse formatted rows where possible. Chronological buffer additions also avoid sorting and rebuilding all lines. Reconnect read markers are synchronized independently of painting. |
| 2. Long outgoing lines | Direct IRC chat, `/msg`, and `/me` split on UTF-8 boundaries, reserving the destination, server prefix and ACTION overhead. The terminal and the browser require confirmation above three parts, and more than 32 are rejected. Each part has its own optimistic echo. Paste review cuts long lines by the same rule. |
| 3. Failing validation | The reported failures and form-helper panic are fixed, with isolated configuration directories. GitHub CI includes vulnerability scanning and runs on Linux, macOS, and Windows. |
| 4. Vulnerabilities | `go.mod` selects Go 1.26.11, requires Go 1.26, and upgrades `x/image`, `x/net` and their related Go dependencies. The pinned CI scan reports zero reachable vulnerabilities. One advisory remains at module level for the unused `x/crypto/openpgp` package, GO-2026-5932; no imported package is affected. |
| 5. Generated binary | `irkki-tui` is removed from the index, with its local executable preserved. Terminal/GUI outputs are ignored. The mockup moves to `docs/tui-scroll-indicator-mockup.html`. Existing Git history is unchanged. |
| 6. Unbounded debug logs | Active tracing rotates at 4 MiB and keeps one backup. Oversized existing logs also rotate when tracing starts. |
| 7. Credential edge cases | Vault writes lock across instances, reload current contents, and reject stale keys after rotation. Creation cannot replace an existing vault. Keychain probing runs off the terminal UI path; the desktop resolves its store lazily on a worker. Both frontends share store selection and the same encrypted vault. |
| 8. Blocking script loading | Startup loads and script management run on the script worker. The Scripts buffer uses a cached listing while an operation is running. Control results are delivered without dropping the busy-state reset. |
| 9. Unknown/unsupported commands | Injected commands are checked locally after Irkki's handlers. Unavailable built-ins and unknown commands produce useful local messages, including guidance about unloaded scripts. Direct IRC unknown commands also explain how to load a script. WeeChat retains its extensible server command handling. |

The smaller findings are covered too: the unreachable return is removed, IRC parse failures have an optional debug callback wired to Irkki's logger, desktop credential hints name the actual store, and the terminal connection dialog is extracted to `internal/tui/connection_dialog.go`. Desktop credential preparation was already delegating to `core.PrepareCredentials`; the missing store-selection and vault-unlock paths are now shared or implemented.

One boundary remains:

- The report explicitly did not audit mouse selection in Scripts or classic-layout mouse handling. No additional manual mouse audit is claimed here.

New regression coverage includes event bursts without dropped messages, cached background rendering, slow script loads while the UI remains responsive, UTF-8/ACTION wire limits, long-message confirmation and stale-session rejection, log rotation, and desktop encrypted-vault unlocking. The pre-existing `other_client_test.go` is preserved and included with the regression tests.

On this Mac, a synthetic 1,000-line background-render benchmark now measures about 10.9 µs, 10.8 KB and 133 allocations per operation. This measures the cached background-message path, not total end-to-end latency. The unread-count clear benchmark measures about 1.8 µs with no allocations.

Final validation on macOS with Go 1.26.11 passed: `go test -race -tags ci ./...`, `go vet -tags ci ./...`, the terminal build, the desktop build with `-tags ci`, and `git diff --check`. The pinned `govulncheck` command above completed successfully with zero reachable vulnerabilities and the unused-package advisory described in item 4. Linux/Windows runners were not executed from this workspace.
