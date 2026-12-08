# OTR private conversations

OTR is enabled and controlled by the official `otr.lua` script. Irkki supplies
the protocols through native libraries, stores keys locally, and guards private-message
sends independently of Lua. There is no helper process or encryption service.

## Build and load

Use a CGO-enabled Irkki build with `-tags libotrng` for OTRv4 and OTRv3.
It offers both versions, prefers v4, and permits v3 for peers without v4. The
negotiated version appears in `/otr status` and the security notices. A build
with `-tags libotr` supports v3 alone. The macOS desktop release (`Irkki.app`) and the Linux `irkki-desktop-otr` archives include the v4 backend with its libraries; the other archives do not. See [development.md](development.md#optional-otr-builds)
for dependencies and build commands. Builds without either library retain the
plaintext guard for protected contacts but cannot negotiate OTR.

The v4 backend is experimental: the published OTRv4 specification is still a
[draft](https://github.com/otrv4/otrv4). The build helper pins libotr-ng and its
curve dependency to tested revisions. This integration has no independent
security audit.

Install the script from the matching irkki-scripts checkout or catalog:

```
/script install otr
/script load otr
/query alice
/otr start
```

Approve the script's `encryption` permission. It allows starting and stopping
sessions, marking fingerprints trusted, and explicitly allowing plaintext.
Both people need clients with a common OTR version (v4 or v3). An unsolicited
OTR request is shown as a notice until you open that private query and accept
with `/otr start`.

When negotiation completes, `/otr status` shows your fingerprint and the
peer's full fingerprint. Compare these with your contact over another trusted
channel. Then, in the same query:

```
/otr verify <the peer's complete fingerprint>
```

OTRv3 fingerprints have 40 hexadecimal digits; OTRv4 fingerprints have 112.
Spaces between fingerprint groups are accepted. Trust is stored separately for
each version and nickname; a verified v4 key does not trust a v3 key. Each person
verifies the other independently. A mismatched fingerprint changes no trust. Outgoing
chat is blocked until the active fingerprint is verified. Incoming encrypted
messages are marked `[OTR UNVERIFIED]` until verified, then `[OTR]`.
Unencrypted incoming messages in a protected query are marked `[UNENCRYPTED]`.

## Commands

| Command | Behavior |
|---|---|
| `/otr` or `/otr status` | Show session state and, after negotiation, fingerprints |
| `/otr start` | Require encryption immediately, persist that requirement, and negotiate the best available version |
| `/otr verify <fingerprint>` | Trust the active key after comparing its full fingerprint out of band |
| `/otr stop` | End the session; keep plaintext sends blocked |
| `/otr off` | End the session and explicitly allow plaintext sends again |

Plain chat, `/msg`, `/me`, and script sends all pass through the same core
guard. Private CTCP other than ACTION is blocked for protected contacts; typing
notifications are suppressed. The native backend fragments protocol messages
to fit IRC's line budget and paces frames to avoid flooding the server.
Ciphertext echoes are hidden; local plaintext echoes remain.

After disconnecting, restart the session with `/otr start`. Identity keys and
verified fingerprints persist, but session keys do not. Active v4 sessions
reject v3 protocol traffic; use `/otr start` to explicitly renegotiate after a
peer changes clients. Remote disconnects, script unloads, script errors, and
unavailable encryption support do not permit
plaintext fallback. If negotiation fails, check Server and use `/otr status`;
messages are not queued or silently resent. A nickname change protects the new
nickname too, but requires fresh negotiation and fingerprint verification.

## Storage and scope

Private keys, instance tags, fingerprints, and `required.json` are under
`<config dir>/irkki/otr/<account hash>/`, outside Lua's store. The hash includes
the profile ID, server address, bound network, and configured IRC username.
V3 key and trust files keep their existing format. V4 adds `identity-v4`,
`fingerprints-v4` and signed profile files without replacing the v3 identity.
Account directories use mode 0700 and data files use mode 0600. Changes to the
profile identity select a different OTR account. Do not copy or edit the policy
file to turn encryption off; use `/otr off` before changing profiles if needed.
Only one connection/process may actively use an OTR identity at a time.

This implementation supports interactive OTRv4 and OTRv3 in direct IRC private
queries, including IRC connections through network-scoped bouncers. Offline
prekey-server initiation, channel/group encryption, SMP authentication, and
encryption through WeeChat/Injected relay APIs are not implemented. Ordinary
ASCII IRC nicknames up to 64 bytes are supported.
RFC1459 nickname aliases are conservatively protected against plaintext, while
protocol sessions and trust remain separate for distinct ASCII nicknames.

OTR protects message content between participating endpoints. IRC still sees
nicknames, routing and timing; bouncers see ciphertext. Local transcripts,
notifications, history, and approved Lua scripts can see decrypted content.
For conversations that must not be stored locally, disable history and avoid
logging scripts. Replayed ciphertext history is not decrypted into a new
session. This integration has automated tests but has not received an
independent security audit.
