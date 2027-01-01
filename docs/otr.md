# OTR private conversations

OTR is enabled and controlled by the official `otr.lua` script. Irkki supplies
the protocols through native libraries, stores keys locally, and guards private-message
sends independently of Lua. There is no helper process or encryption service.

## Build and load

Use CGO and the system libotr for OTRv3. Build with `-tags libotr` for the
terminal or `-tags 'gui libotr'` for both interfaces. The `irkki-desktop-otr` downloads for macOS (universal disk image) and Linux (archives and AppImages) are built that way and
carry libotr and its libraries with them, along with Signal support. The other
archives do not. See [development.md](development.md#optional-otr-builds) for
dependencies and build commands. Builds without libotr retain the plaintext
guard for protected contacts but cannot negotiate OTR.

Install the script from the matching irkki-scripts checkout or catalog:

```
/script install otr
/script load otr
/query alice
/otr start
```

Approve the script's `encryption` permission. It allows starting and stopping
sessions, marking fingerprints trusted, and explicitly allowing plaintext.
Both people need an OTRv3 client. An incoming
OTR request is accepted automatically and noted in that conversation.

When negotiation completes, `/otr status` shows your fingerprint and the
peer's full fingerprint. Compare these with your contact over another trusted
channel. Then, in the same query:

```
/otr verify <the peer's complete fingerprint>
```

Once you have compared them, `/otr trust` does the same without retyping:
it verifies the fingerprint Irkki last showed for that person, and refuses if
their key has changed since. Run it only after the comparison, because it
takes your word for it.

Fingerprints have 40 hexadecimal digits. Spaces between fingerprint groups are
accepted. Trust is stored separately for each nickname. Each person
verifies the other independently. A mismatched fingerprint changes no trust. Outgoing
chat is blocked until the active fingerprint is verified.

A small padlock sits next to the nickname on every line of a protected query.
It differs in shape as well as colour, so it reads without the colour:

| Padlock | Meaning |
|---|---|
| Solid, green | Encrypted, and the peer's fingerprint is verified |
| Outlined, amber | Encrypted, but the fingerprint hasn't been compared yet |
| Open, red | Arrived unencrypted in a query that requires encryption |

Your own lines carry one too once the message has gone out encrypted. The
terminal UI draws the same states as `⚿` (verified), `⚿?` (not verified) and
`!` (unencrypted), in the same colours. A conversation that doesn't use OTR has
no padlock. Only Irkki's own OTR layer can add one: a lock in a message, a
bouncer's tags or an Injected event from the network is ignored, and a WeeChat
line can't show one at all.

## Commands

| Command | Behavior |
|---|---|
| `/otr` or `/otr status` | Show session state and, after negotiation, fingerprints |
| `/otr start` | Require encryption immediately, persist that requirement, and negotiate the best available version |
| `/otr verify <fingerprint>` | Trust the active key after comparing its full fingerprint out of band |
| `/otr trust` | Trust the peer fingerprint last shown for this query, after you compared it out of band |
| `/otr stop` | End the session and carry on in plaintext, with each line marked by the open red padlock |
| `/otr off` | End the session and drop the protection, so plaintext lines carry no marker |

Plain chat, `/msg`, `/me`, and script sends all pass through the same core
guard. Private CTCP other than ACTION is blocked for protected contacts; typing
notifications are suppressed. The native backend fragments protocol messages
to fit IRC's line budget and paces frames to avoid flooding the server.
Ciphertext echoes are hidden; local plaintext echoes remain.

In the desktop client, on direct IRC and Injected, the header of a private conversation shows the state of
the session as soon as negotiation completes, whoever started it, even before a
message has arrived. "encrypted, not verified: verify to send" means the session
is up and your messages are held until you verify: use **Verify…** there.

The buffer list and the buffer switcher draw the same padlock beside a private
conversation while its session is encrypted: green once verified, amber until
then. A conversation in plaintext has none. In the desktop client, resting the
pointer on a padlock says which it is, and the header and padlocks follow the
session as it changes, including when the other side ends it without a message.

When someone else starts OTR with you, Irkki accepts on its own. You don't need
to type `/otr start`. From that moment plaintext to them is blocked, and your own
messages are held until you verify their fingerprint. A stray `?OTR Error` line
or an unusable nickname is ignored and starts nothing.

`/otr stop` is remembered only until Irkki restarts. After a restart a protected
contact is blocked again until you run `/otr stop` or `/otr start`. If the other
person starts OTR again, the session resumes and your lines are encrypted again.
Notices and raw lines to a stopped contact stay blocked.

After disconnecting, restart the session with `/otr start`. Identity keys and
verified fingerprints persist, but session keys do not. Use `/otr start` to
renegotiate after a peer changes clients. Remote disconnects, script unloads, script errors, and
unavailable encryption support do not permit
plaintext fallback. If negotiation fails, check Server and use `/otr status`;
messages are not queued or silently resent. A nickname change protects the new
nickname too, but requires fresh negotiation and fingerprint verification.

## Irkki Relay

A terminal attached over the [Irkki Relay API](irkki-relay.md#otr-conversations) can read and verify direct IRC OTR conversations when the host's listener has `-otr`. It is off unless you add it.

## WeeChat Relay (development branch only)

On a WeeChat Relay connection Irkki does no OTR of its own. WeeChat's
development branch (5.0.0-dev) has a built-in `otr` plugin, and Irkki hands
`/otr` to it. **No released WeeChat has this plugin**, including 4.10.x; it is
listed as unreleased in WeeChat's ChangeLog. Against an older WeeChat, `/otr`
says so and tells you which version the relay runs.

Type WeeChat's commands in a private query, not Irkki's:

```
/otr start
/otr status
/otr trust
/otr finish
```

WeeChat's plugin has its own subcommands (`start`, `refresh`, `finish`, `end`,
`status`, `trust`, `distrust`, `smp`, `log`, `policy`, `fingerprint`; see
`/help otr` in WeeChat). They are not the ones in the [table above](#commands), and `otr.lua`
is not involved: on a WeeChat profile Irkki ignores a loaded `otr.lua` and
forwards the line. The plugin has libotr 4.1.1 built in.

The desktop client drives the plugin from the conversation header, as it does
for its own OTR. **Start OTR** sends `/otr start`, **End** sends `/otr finish`,
and **Verify…** offers **Status** (`/otr status`, which prints both
fingerprints) and **Trust** (`/otr trust`). WeeChat has no way to check a typed
fingerprint, so compare the peer's with your contact first and then press Trust.
These buttons need no OTR library in Irkki, because WeeChat does the work. The
plugin's answers appear as lines in the conversation.

The padlock follows the plugin's own messages ("Authenticated OTR session
started", "Unauthenticated OTR session started", "OTR session ended" and a few
more) and, when none has arrived, the buffer variables `otr_encrypted` and
`otr_authenticated` that WeeChat keeps for its status bar. The message wording is
the plugin's English text, so on a WeeChat in another language the padlock falls
back to the variables. WeeChat only refreshes those while a bar shows the OTR
item, so a headless WeeChat can leave them stale. The padlock appears in the
header and the buffer list, not beside each line, and Irkki still cannot block a
send on WeeChat's behalf.

The encryption runs inside WeeChat, so what Irkki receives is already
decrypted: messages, history and every other client attached to that WeeChat
read normally. The plugin's notices arrive as lines from `=otr=`. Keys,
fingerprints and trust live in WeeChat's config folder, not Irkki's, and
Irkki's plaintext guard does not apply. Whether messages are
protected is whatever `/otr status` reports in WeeChat. Between WeeChat and
Irkki the relay link carries plaintext, so use TLS for it.

Checked against WeeChat 5.0.0-dev built from source: two instances negotiated a
session through a local IRC server, and a relay client read the decrypted
messages and the plugin's replies.

## Injected

OTR works on Injected profiles too, with Irkki's own encryption, so the same
build and the same `/otr` commands apply. Open a private conversation and run
`/otr start`. Each network of your Injected account has its own keys and
contacts, kept next to the direct IRC ones (see below).

The desktop client's header buttons and padlocks work there as they do on direct
IRC. Opening a conversation with `/query` or **Message** opens it on the
backend as well, so **Start OTR** works straight away.

Every way of writing to a protected person goes through OTR: plain chat, `/me`,
`/msg` and `/query`. `/notice` and raw `PRIVMSG` or `NOTICE` lines to that
person are refused, since they would go out as plaintext. Typing notifications
to them stop. Ciphertext echoes from the server are hidden and your own
plaintext line stays. Stored history that holds ciphertext shows
`[OTR history: ciphertext cannot be replayed]`, and a handshake older than a
minute is never negotiated.

Injected's event stream leaves OTR frames out of the `message` event, so Irkki
reads them from the `raw` event, which carries every line the server received.
If your Injected server stops sending them there, the handshake never completes
and sending to that person stays blocked until `/otr off`. Chats encrypted with
Injected's own `/secure` can't be read by any API client. Irkki shows them as
"Injected encrypted chat" and you open them in an Injected app.

Injected allows 30 messages a minute, and every OTR frame is one message, so
the first negotiation can take a while. Irkki waits for a free slot and never
drops a frame. Chat you send during that time queues behind the handshake.

## Signal protocol (optional build)

A build made with `-tags libsignal` can also talk to a contact over the Signal
protocol (X3DH with a post-quantum Kyber prekey, then the Double Ratchet),
using Signal's own libsignal library. Pick it per contact:

```
/otr start signal
```

Both people need a build with Signal support. This is not the Signal
messenger. It is the same cryptography carried inside ordinary IRC private
messages, so a Signal app cannot be the other end. Contacts that still use OTR
keep using it, and each contact sticks to the engine it began with. An
incoming Signal request is accepted automatically, like an OTR one, and
plaintext sends to that person are blocked from then on.

The handshake is interactive, so both people must be online. There are no
offline prekeys. Frames look like `?SIG1|<id>|<n>|<total>|<data>` and are split
to fit your line limit. A key bundle takes several lines, so the first
handshake is slower on a rate-limited backend like Injected.

Verification works like OTR but with a 60-digit safety number instead of a
fingerprint. `/otr status` shows it in twelve groups of five. Compare it with
your contact over another channel, then run `/otr trust` or
`/otr verify <number>`. Chat stays blocked until you have. The number does not
change when someone changes nickname. If a contact's identity key changes,
nothing from the new key is accepted. Run `/otr off`, which forgets the old
key and its verification, then `/otr start signal` and verify again.
`/otr stop` ends the session but keeps the key and your verification.

Ratchet state survives restarts, so a conversation resumes without a new
handshake. It lives in `signal-state` in the account directory (mode 0600,
written atomically after every message) next to `signal-meta.json` and
`protocols.json`. Unlike the rest of this page, that file holds session keys
in the clear on disk, as libotr's key files do. Encrypting it with the OS
keychain is a possible follow-up. Group chats are not supported.

**License.** libsignal is AGPL-3.0, so any binary built with `-tags libsignal`
is AGPL-3.0 as a whole. In releases that means the `irkki-desktop-otr`
downloads on macOS and Linux. The disk image, Linux archives and
AppImages carry the AGPL text and a note on where
the source is. The `irkki` and `irkki-desktop` downloads, default builds and
builds with only `-tags libotr` do not include libsignal and are GPL-3.0. This
protocol has automated tests, including two accounts talking through the real
code path, but it has only been tested against itself and has not been audited.

## Storage and scope

Private keys, instance tags, fingerprints, and `required.json` are under
`<config dir>/irkki/otr/<account hash>/`, outside Lua's store. The hash includes
the profile ID, server address, bound network, and configured IRC username. For
Injected it is the API address, the account and the network instead.
Key and trust files use libotr's own format.
Account directories use mode 0700 and data files use mode 0600. Changes to the
profile identity select a different OTR account. Do not copy or edit the policy
file to turn encryption off; use `/otr off` before changing profiles if needed.
Only one connection/process may actively use an OTR identity at a time.

This implementation supports interactive OTRv3 in direct IRC private
queries, including IRC connections through network-scoped bouncers and
Injected. Channel/group encryption and SMP
authentication are not implemented. WeeChat Relay is handled by WeeChat itself, development branch only (see above). Ordinary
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
