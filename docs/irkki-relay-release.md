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

## Release blockers

### 1. Prevent silent gaps in busy channels

The live view contains the latest 100 visible lines per buffer. The server waits about 250 ms between updates. At 1,000 messages/s, roughly 250 messages can arrive between snapshots. A valid revision delta can therefore omit messages even when the final window is correct. Explicit history reaches only the latest 1,000 retained lines.

- [ ] Track delivery per buffer and connection epoch. Use a bounded replay window to fill gaps automatically. Do not infer dropped messages from gaps in globally allocated history cursors.
- [ ] Make expired history or an unrecoverable gap visible to the guest. Keep replay ordered, suppress duplicates and respect access filters, private-message boundaries and read markers.
- [ ] Repeat the hot-channel test. Require all 4,000 messages in order without manual paging under normal conditions. Test a stalled guest beyond retention separately and require an explicit gap indication.

### 2. Load large networks within the response limit

With 100 members and 100 lines per channel, 400 channels returned HTTP 200 at roughly 7.7 MB. With 500 channels, the initial state exceeded the 8 MiB limit and returned HTTP 503. The limit is measured in bytes, so channel count alone cannot predict success. The initial incremental WebSocket frame is also size-limited.

- [ ] Page or chunk the initial state while keeping each response bounded. Bind pages to a consistent epoch, revision and access policy. Handle concurrent updates during startup and restart interrupted transfers safely.
- [ ] Verify both the state endpoint and WebSocket startup with 500 channels and 50,000 memberships. Check every allowed buffer, roster and history boundary. Check that filtered buffers never appear.
- [ ] Give guests an actionable error if a snapshot cannot be loaded. Prevent endless retries on a permanently oversized response.

### 3. Reduce allocation and latency under sustained traffic

The sustained run allocated about 63 GiB cumulatively across the test process and triggered 538 garbage collections. This measures allocation churn, not peak resident memory. In a separate four-second peak profile, creating and building string replacers accounted for about 81% of sampled allocation bytes. The profile points to IRC roster case folding in `internal/irc/roster.go`.

- [ ] Reuse case-folding machinery and verify ASCII, RFC1459 and strict RFC1459 behavior, including changes to the server’s case mapping.
- [ ] Avoid rebuilding unchanged member lists and buffers on each update. Inspect host publication, client state encoding and guest installation together.
- [ ] Repeat the profiles and sustained run on the same toolchain. Record allocations, garbage collections, peak resident memory, p50/p95 lag and catch-up time. Verify that backlog stays bounded over a longer run and measure actual host input and rendering responsiveness.

## Remaining release validation

- [ ] Exercise multiple simultaneous guests, including one slow reader. Verify isolation, bounded queues, connection limits and cleanup after disconnect.
- [ ] Test between two machines, including the planned `nixsec` host. Verify HTTPS with trusted and rejected certificates and loopback HTTP through an SSH tunnel. Use temporary credentials and synthetic channels.
- [ ] Run real direct IRC, WeeChat and Injected sessions. Check join, part, topic, nick, actions, private messages, WHOIS, operator actions, history and read synchronization. Confirm that a `noweb` guest works and cannot host.
- [ ] Interrupt connections during startup, history paging and sends. Check backoff, manual disconnect, restart, session expiry, stale targets and read markers. Confirm that uncertain sends are never automatically repeated.
- [ ] Review authentication, token revocation, vault locking, logs and explicit cleartext opt-in. Test read-only access and all filters on snapshots, live updates, history and writes. Check browser isolation, encrypted conversations and private replay. All guests currently share the listener policy.
- [ ] Run the full suite, race checks, build variants and strict documentation build. Update the changelog and guide with the verified behavior and remaining limits. Review the final diff before merging to main or tagging a release.

## Reproduce the baseline

Run from the repository root with loopback TCP available. Use the same toolchain for comparisons. Run profiles separately from timing measurements.

~~~sh
export GOTOOLCHAIN=go1.26.12
go test -tags ci,integration -run '^TestRelayLoad$' -count=3 -timeout 150s -v ./internal/tui
go test -tags ci,integration -run '^TestRelay(SustainedLoad|SnapshotCapacity)$' -count=1 -timeout 120s -v ./internal/tui
out=$(mktemp -d)
go test -tags ci,integration -run '^TestRelayLoad$/^peak$' -count=1 -o "$out/relay.test" -cpuprofile="$out/cpu.pprof" -memprofile="$out/alloc.pprof" ./internal/tui
go tool pprof -top -alloc_space "$out/relay.test" "$out/alloc.pprof"
go tool pprof -top -cum "$out/relay.test" "$out/cpu.pprof"
~~~

**Read the verbose results even when Go reports PASS.** The current tests characterize the hot-channel gap and the 500-channel rejection. They allow those outcomes. Tighten the assertions as each fix lands so a recurrence fails CI.
