# Irkki Relay release checklist

**30 December 2026 · Preview in 0.4.1.** The synthetic delivery, startup and guest isolation tests passed. Start with real backend sessions. The [relay guide](irkki-relay.md) describes the commands, permissions and protocol.

## Remaining work for the preview

### 1. Test real backends

Use a test channel and consenting test accounts. For each backend, record the host and guest builds, upstream version, options, results and any failures. The synthetic WeeChat-style load fixture does not exercise a live upstream.

- [ ] Direct IRC
- [ ] WeeChat
- [ ] Injected

Run these checks on each backend and compare the host, guest and upstream results.

| Area | Expected result |
| --- | --- |
| Server buffers | MOTD, notices and numerics reach the guest, earlier ones included. Your own lines to a service, private chat messages and channel keys don't. Run `/notice NickServ test` on a WeeChat host and check that guests don't get it. Check this on WeeChat in particular, where the rules read line tags. |
| Failures and long text | On a WeeChat and an Injected host, a long message asks once and arrives whole. Stopping the host mid-send reports that it may have been sent. |
| Slow link | A guest throttled to about 2 Mbit/s with many busy channels connects and stays connected. |
| Channels | Text and `/me` arrive once. Join, part, topic changes and nick changes reach the intended network. |
| Nickname menu | WHOIS replies reach the requesting guest. Op, deop, voice, devoice and kick update the correct channel and roster. |
| Private messages | With `-queries`, open a query and exchange replies. Have a second account message you without opening a query, and check that it arrives and alerts. Verify that earlier lines of open chats appear without alerting and that service chats show what the service said and none of what you typed to it. |
| Replies and services | `/mode`, `/ctcp` and `/msg NickServ` answers reach the guest on direct IRC. |
| Alerts and typing | A mention alerts the guest once. Reconnecting and loading history alert nothing. Typing indicators appear and clear. |
| History and reads | Page Up and mouse scrolling preserve the reading position. By default guest reads leave host markers alone. With `-sync-reads`, only displayed lines are marked read. |

### 2. Verify recovery after interruptions

- [ ] Drop the connection during startup and history paging. Check reconnect backoff, fresh state after a listener restart and rejection of stale pages, send targets and read markers.
- [ ] Leave a half-written message on the guest, then drop an upstream network and restart the listener. Check that it returns to the same channel and that sending after the restart asks first.
- [ ] Interrupt a send after the host accepts it but before the guest receives confirmation. Verify that reconnecting never resends it automatically.
- [ ] Exercise session expiry, `/remote disconnect` and `/relay disconnect ID`. Check that explicit disconnects stop retries and that revoked or expired tokens cannot fetch state or write.

### 3. Review access and privacy

- [ ] Check login throttling, `-trust-proxy` behind the real proxy, `/relay logins`, autostart, password rotation and vault locking. Inspect logs for credentials and tokens. Verify that both ends require explicit opt-in for non-loopback HTTP.
- [ ] Apply network, server and channel filters separately and together. Check initial pages, live updates, replay, history and writes, including stale IDs. Verify every write fails on a read-only listener.
- [ ] Test browser and relay sessions together. Verify that private approvals stay separate, encrypted conversations stay hidden unless the listener has `-otr`, and private lines never appear in replay or history paging. All relay guests share the listener policy.

### 4. Check sustained performance

- [ ] Reduce repeated host roster projection and guest JSON encoding and decoding of unchanged buffers. Compare allocations and delivery lag with the [recorded results](#after-roster-optimization-and-live-replay).
- [ ] Run longer than the 20-second baseline with terminal drawing enabled. Track whether backlog grows, measure catch-up time and record host input and rendering latency.

### 5. Prepare the release candidate

- [ ] Connect a `noweb` guest to a regular host. Verify that the guest cannot start a listener. Check that relay management stays in `/relay` and `/remote` and outside the connection manager.
- [ ] Update `CHANGELOG.md` and the relay guide with verified behavior and remaining limits.
- [ ] Rerun the full suite, race checks, regular and `noweb` builds, [load tests](#reproduce-the-measurements) and strict documentation build on the final revision. Record the revision and results, then review the diff against `main`.

## Completed verification

At `58cfc2f`, the full Go suite with the `ci` tag, targeted `noweb` checks, relay capacity and slow-reader integration tests, and strict documentation build passed after the rebase. The relay integration suite also passed under the race detector before the rebase.

- [x] **Guest isolation and capacity.** Two active guests continued receiving changes while a third stopped reading a 6 MiB update. The host timed out the blocked write in about five seconds and released the session. A separate test filled 16 sockets, rejected the 17th, fetched state, sent a message, loaded history and reused a freed slot. Closing all guests left no session tokens. The relay integration suite passed under the race detector.
- [x] **Two-machine transport.** A temporary Linux x86-64 host served synthetic data to two macOS guests over loopback SSH forwards. The guest rejected an untrusted certificate and connected after explicitly trusting the temporary certificate. The HTTPS and HTTP guests each sent a message and received both updates. The private buffer stayed hidden. This check covered tunneled connections only.
## What the load tests showed

The baseline used one synthetic WeeChat-style source, one guest and HTTP over loopback on macOS ARM64 with Go 1.26.12. The test exercises host projection, login with a test verifier, incremental WebSocket updates and installation in the guest’s terminal buffers. It excludes upstream network traffic, password hashing, terminal drawing and on-disk history. The messages were 80 bytes each. Each channel started with 100 lines. Membership counts include the host nick in each channel.

| Traffic | Offered rate | Duration | Unique messages installed live | Observation |
| --- | ---: | ---: | ---: | --- |
| 300 channels, 30,000 memberships | 5,000/s | 4 s | 20,000 of 20,000 | All messages arrived in three repeated runs. |
| Same network | 20,000/s | 4 s | 80,000 of 80,000 | All messages arrived in three repeated runs. |
| Same network | 20,000/s | 20 s | 400,000 of 400,000 | Catch-up took the total elapsed time to 22.76 s. Median lag was 2.53 s and p95 was 4.04 s. |
| One channel, 1,000 members | 250/s | 4 s | 1,000 of 1,000 | All messages arrived in three repeated runs. |
| One channel, 1,000 members | 1,000/s | 4 s | 1,600–1,652 of 4,000 | Across three runs, 1,800 messages remained unavailable through relay history after paging. |

The sustained run delivered about 17,576 messages/s including catch-up. The 20,000/s input rate is not a sustainable throughput claim. The single-channel result describes what the guest missed. The host retained the original lines.

### Feature branch verification

A separate run on the isolated relay branch reproduced all three issues. The guest installed 1,646 of 4,000 busy-channel messages live and recovered 554 more through history, leaving 1,800 missing. The 500-channel state request returned HTTP 503. All 400,000 distributed messages arrived in 22.36 seconds, with 3.62 seconds of p95 lag and 66,133 MiB of cumulative allocations.

### After roster optimization and live replay

The same busy-channel test delivered all 4,000 messages in order without manual paging in three runs. A separate two-terminal test advanced the host by 1,100 lines in one update. The guest reported the expired gap. These checks cover channels on a continuous connection. Reconnecting still starts a fresh window.

| Sustained test, 300 channels | Before | After |
| --- | ---: | ---: |
| Unique messages installed | 400,000 | 400,000 |
| Time including catch-up | 22.36 s | 20.35 s |
| Median lag | 2.44 s | 200 ms |
| 95th-percentile lag | 3.62 s | 306 ms |
| Cumulative allocations | 66,133 MiB | 14,722 MiB |
| Garbage collections | 551 | 138 |

The four-second peak run was profiled separately. Maximum resident memory was about 227 MiB for the combined test process. Roster list construction and transcript projection accounted for about 23% and 16% of sampled allocation bytes. JSON decoding remained a significant cost on the guest. Before paging, the 500-channel snapshot still returned HTTP 503.

## Delivery and performance fixes

### 1. Busy-channel delivery

The live view contains the latest 100 visible lines per buffer. The server waits about 250 ms between updates. At 1,000 messages/s, roughly 250 messages can arrive between snapshots. The host now sends intervening channel lines separately when consecutive live windows have no overlap. Explicit history reaches only the latest 1,000 retained lines.

- [x] Match the previous tail and the new window by exact cursor within the same buffer, binding and epoch. Bound automatic replay and exclude private conversations.
- [x] Report unrecoverable gaps to the guest, reject duplicate replay cursors and check access before sending retained lines.
- [x] Repeat the hot-channel test. Require all 4,000 messages in order without manual paging under normal conditions. Test a stalled guest beyond retention separately and require an explicit gap indication.

### 2. Load large networks within the response limit

With 100 members and 100 lines per channel, 400 channels fit in one 7.72 MB HTTP response. The 500-channel fixture now fits in two responses of about 4.83 MB each. The same fixture previously returned HTTP 503. Each page must fit in an 8 MiB response or frame. The combined limit is 32 MiB over at most 16 pages. Buffer size determines capacity.

In a separate loopback run, the guest installed 500 channels and 50,000 memberships in 255 ms. It received 20,000 of 20,000 messages offered at 5,000/s over four seconds. The 95th-percentile lag was 349 ms.

- [x] Pin one filtered snapshot across pages. Check concurrent changes during HTTP and WebSocket startup, interrupted connections and invalid or reused continuations.
- [x] Validate each member and all 100 history lines and cursors per channel over HTTP and WebSocket. Exclude an extra channel and remove write targets on a read-only listener.
- [x] Stop automatic retries on an explicit size error and direct the guest to the host’s network and channel filters.

### 3. Roster allocation and latency

The original sustained run allocated about 63 GiB cumulatively across the test process and triggered 538 garbage collections. This measures allocation churn, not peak resident memory. In a separate four-second peak profile, creating and building string replacers accounted for about 81% of sampled allocation bytes. The profile points to IRC roster case folding in `internal/irc/roster.go`.

- [x] Reuse case-folding machinery and verify ASCII, RFC1459 and strict RFC1459 behavior, including changes to the server’s case mapping.
- [x] Skip unchanged guest rosters and avoid searching unrelated channels for identities supplied by a snapshot.
- [x] Repeat the profiles and sustained run on the same toolchain. Record allocations, garbage collections, peak resident memory, p50/p95 lag and catch-up time.

## Reproduce the measurements

Run from the repository root with loopback TCP available. Use the same toolchain for comparisons. Run profiles separately from timing measurements.

~~~sh
export GOTOOLCHAIN=go1.26.12
go test -tags ci,integration -race -count=1 -timeout 90s ./internal/relayapi
go test -run '^$' -bench '^BenchmarkRoster' -benchmem -benchtime=250ms -count=5 ./internal/irc
go test -tags ci,integration -run '^TestRelayLoad$' -count=3 -timeout 150s -v ./internal/tui
go test -tags ci,integration -run '^TestRelay(SustainedLoad|SnapshotCapacity)$' -count=1 -timeout 120s -v ./internal/tui
out=$(mktemp -d)
go test -tags ci,integration -run '^TestRelayLoad$/^peak$' -count=1 -o "$out/relay.test" -cpuprofile="$out/cpu.pprof" -memprofile="$out/alloc.pprof" ./internal/tui
go tool pprof -top -alloc_space "$out/relay.test" "$out/alloc.pprof"
go tool pprof -top -cum "$out/relay.test" "$out/cpu.pprof"
~~~

The load test fails on missing live messages. The capacity test requires complete results for paging clients and checks that legacy HTTP clients still receive 503 for oversized snapshots.
