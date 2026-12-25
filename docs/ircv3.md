# IRCv3 support

Irkki requests a capability only when the server advertises it, and each network negotiates on its own. A server that rejects `CAP` still works, unless you configured SASL. Then the connection fails instead of falling back.

| Capability | Behavior |
| --- | --- |
| `cap-notify` (CAP 302) | Handles multiline LS and runtime NEW/DEL |
| `sasl` | PLAIN only, and it fails closed |
| `message-tags` | Parsed and kept. TAGMSG never shows up as a chat line |
| `+typing` (client tag) | Shows who is typing. Telling others when you type is opt-in, see [Typing notifications](usage.md#typing-notifications) |
| `server-time` | Drives timestamps, with receive time as the fallback |
| `multi-prefix` | Keeps every prefix and groups by the highest rank |
| `away-notify`, `account-notify`, `account-tag` | Away and account state in the nicklist and user info |
| `extended-join`, `userhost-in-names`, `chghost`, `invite-notify` | Richer join, host and invite handling |
| `echo-message` | Shows server echoes instead of local copies |
| `standard-replies` | `FAIL`, `WARN` and `NOTE` show as readable lines, such as `FAIL JOIN (NEED_REGISTRATION): You need an account`. A reply that names a channel appears in that channel, and the rest go to the server buffer |
| `batch` | Nested batches, with history applied in one step |
| `draft/chathistory`, `chathistory` | `/history` and initial history |
| `draft/read-marker`, `soju.im/read` | Synced read positions |
| `soju.im/bouncer-networks` | soju network discovery |
| `znc.in/self-message`, `znc.in/playback` | ZNC support |

Message IDs deduplicate history against the lines kept in the buffer, and Irkki honors the server's `PREFIX`, `CHANMODES` and `CASEMAPPING`.

## Missing

Labeled responses, server-side search, extended-monitor, SASL EXTERNAL, STS, `setname`, reactions, replies, redaction and multiline messages.

Specifications live at <https://ircv3.net/irc/>.
