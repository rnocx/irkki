# Irkki Relay release checklist

**Status as of 30 December 2026 — unreleased preview.** Keep the relay in preview until the delivery, capacity and performance issues below are resolved and the remaining validation is recorded. See the [relay guide](irkki-relay.md) for setup, permissions and protocol details.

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

## Release checklist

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

### 3. Reduce allocation and latency under sustained traffic

The sustained run allocated about 63 GiB cumulatively across the test process and triggered 538 garbage collections. This measures allocation churn, not peak resident memory. In a separate four-second peak profile, creating and building string replacers accounted for about 81% of sampled allocation bytes. The profile points to IRC roster case folding in `internal/irc/roster.go`.

- [x] Reuse case-folding machinery and verify ASCII, RFC1459 and strict RFC1459 behavior, including changes to the server’s case mapping.
- [x] Skip unchanged guest rosters and avoid searching unrelated channels for identities supplied by a snapshot.
- [ ] Reduce repeated host roster projection and guest encoding and decoding of unchanged buffers.
- [x] Repeat the profiles and sustained run on the same toolchain. Record allocations, garbage collections, peak resident memory, p50/p95 lag and catch-up time.
- [ ] Verify that backlog stays bounded over a longer run and measure actual host input and rendering responsiveness.

## Remaining release validation

- [x] **Guest isolation and capacity.** Two active guests continued receiving changes while a third stopped reading a 6 MiB update. The host timed out the blocked write in about five seconds and released the session. A separate test filled 16 sockets, rejected the 17th, fetched state, sent a message, loaded history and reused a freed slot. Closing all guests left no session tokens. The relay integration suite passed under the race detector.
- [x] **Two-machine transport.** A temporary Linux x86-64 host served synthetic data to two macOS guests over loopback SSH forwards. The guest rejected an untrusted certificate and connected after explicitly trusting the temporary certificate. The HTTPS and HTTP guests each sent a message and received both updates. The private buffer stayed hidden. This check covered tunneled connections only.
- [ ] Run real direct IRC, WeeChat and Injected sessions. Check join, part, topic, nick, actions, private messages, WHOIS, operator actions, history and read synchronization. Confirm that a `noweb` guest works and cannot host.
- [ ] Interrupt connections during startup, history paging and sends. Check backoff, manual disconnect, restart, session expiry, stale targets and read markers. Confirm that uncertain sends are never automatically repeated.
- [ ] Review authentication, token revocation, vault locking, logs and explicit cleartext opt-in. Test read-only access and all filters on snapshots, live updates, history and writes. Check browser isolation, encrypted conversations and private replay. All guests currently share the listener policy.
- [ ] Run the full suite, race checks, build variants and strict documentation build. Update the changelog and guide with the verified behavior and remaining limits. Review the final diff before merging to main or tagging a release.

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
