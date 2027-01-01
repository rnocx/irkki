# Command reference

In this table, **Both** means the terminal and desktop clients. Use `/web` in the terminal to [manage browser access and sessions](web.md#manage-access-from-the-terminal). The browser has its own [command list](web.md#browser-commands).

In Irkki, `/help` opens [the same list](usage.md#commands) in a buffer you can filter, and `/help command` opens it at that command. On a WeeChat Relay connection `/help` goes to WeeChat instead, so `/help otr` or `/help irc.look.color_nicks_in_names` reads WeeChat's own documentation. Use `/help irkki` there for this list, and `/help irkki join` to describe one of Irkki's commands.

On [WeeChat connections](connections.md#choosing-where-a-command-runs), `/wc command` and `/weechat command` run a remote command. `/irkki command` selects a built-in client command. Use `/script weechat` to manage loaded remote scripts. The terminal also supports local `/clear` on these connections.

| Command | Action | Available in |
| --- | --- | --- |
| `/join #channel [key]` | join a channel, with its key if it has one | Both |
| `/part [#channel] [reason]` | leave a channel | Both |
| `/query nick` | open a private conversation | Both |
| `/msg nick message` | send a private message | Both |
| `/me action` | send an action to this conversation | Both |
| `/relay [add api\|tls.api … [-network=ID] [-server=NAME] [-channel=#NAME] [-read-only] [-chat-only] [-no-status] [-commands] [-moderate] [-queries] [-sync-reads] [-otr] [-trust-proxy]\|networks\|password\|start\|stop\|restart\|status\|list\|clients\|logins\|autostart on\|off\|disconnect <id>\|remove]` | host an Irkki relay | Terminal |
| `/remote add <name> <url> [-allow-plain] \| list \| status [name] \| connect\|reconnect\|disconnect\|remove <name> \| autoconnect <name> on\|off \| run <name> status\|clients\|logins\|list\|networks\|connect\|disconnect\|reconnect\|join` | manage an Irkki relay connection | Both |
| `/web [start\|stop\|restart\|status\|password\|sessions\|logins\|revoke <id\|all>\|help]` | manage local browser access | Terminal |
| `/upgrade [check\|-force]` | restart into the installed Irkki if it changed | Terminal |
| `/vault [lock\|unlock\|passwd]` | lock or unlock the encrypted password file, or change its master password | Both |
| `/version [-o]` | show the Irkki release, commit and build time (-o: send it to this conversation) | Both |
| `/nick nickname` | change your nickname | Both |
| `/whois nickname` | look up a nickname (results in Server) | Both |
| `/userinfo nickname` | show learned account/presence details | Both |
| `/nickmenu` | open nickname actions | Terminal |
| `/topic [text]` | view or set the channel topic (/topic - clears it) | Both |
| `/clear` | clear this buffer's local transcript | Desktop |
| `/help [command]` | list commands, or describe one | Both |
| `/mentions` | open your mentions | Both |
| `/next` | jump to the next unread buffer | Terminal |
| `/share [path]` | review a file upload | Desktop |
| `/paste [text or file path]` | review text before sending it: as lines, one draft line, an upload or an encrypted PrivateBin paste | Both |
| `/upload [path]` | upload a file after review (default files.nixsec.se) | Terminal |
| `/cancel` | stop pending sends and uploads | Terminal |
| `/list [search]` | browse channels | Desktop |
| `/buffer` | manage visible, hidden and ordered buffers | Desktop |
| `/hide` | hide this buffer | Desktop |
| `/close` | close this buffer (on Server, the network; on an Injected network in the desktop client, only its sidebar entry) | Both |
| `/go [number\|name]` | jump to a buffer by number or name, or back to the last one | Both |
| `/numbers [on\|off]` | show or hide buffer numbers in the buffer list | Both |
| `/move N` | move this buffer to position N | Both |
| `/ignore [nick or mask]` | ignore a nickname or mask | Both |
| `/unignore [nick or mask]` | stop ignoring a nickname or mask | Both |
| `/events [on\|off]` | show or hide join/part/quit lines, or toggle with no argument | Both |
| `/mentionwin [on\|off]` | show or hide the Mentions window (not shown when a highmon buffer exists) | Terminal |
| `/script [list\|available\|upgrade\|install\|update\|load\|unload\|reload\|enable\|disable\|autoload\|unautoload\|revoke\|view\|edit\|events\|settings] [name]` | manage Lua scripts, edit source and inspect events in Classic and desktop | Both |
| `/debug [on\|off\|state]` | trace unread/mention handling to a local file for troubleshooting | Both |
| `/catchup [filter]` | browse unread buffers and mentions or choose channels | Both |
| `/saved` | open saved lines | Both |
| `/find [words]` | find text in the current buffer | Both |
| `/status` | customize the Classic status bar | Terminal |
| `/search [from:nick] [in:#channel] [net:network] words` | search the saved chat history across your networks | Both |
| `/typing [show\|send] [on\|off]` | show who is typing, and choose whether others see when you are (sending is off by default) | Both |
| `/notify [off\|desktop\|terminal\|bell\|test]` | alert on mentions and private messages: a desktop notification, a terminal notification (works over SSH) or the bell | Both |
| `/mute [on\|off]` | keep this buffer quiet: no alerts or unread count, mentions still show | Both |
| `/hideevents [on\|off]` | hide join/part/quit lines in this buffer only | Both |
| `/quiet` | limit membership events to recent speakers or turn the filter off | Desktop |
| `/cap [offered]` | list negotiated IRCv3 capabilities (offered: what the server advertised) | Both |
| `/history` | load older messages | Both |
| `/networks` | manage WeeChat, Injected or soju networks or refresh bouncer networks | Both |
| `/layout` | open the Classic buffer layout manager | Terminal |
| `/split [horizontal\|vertical] [buffer]` | show another buffer in a resizable split | Terminal |
| `/focus [mentions]` | focus the other split buffer or global Mentions | Terminal |
| `/unsplit` | close the secondary buffer pane | Terminal |
| `/connect [profile name]` | connect to a saved profile, or open Connections (Ctrl+N) without a name | Both |
| `/disconnect [server name]` | disconnect this network, or a saved server by name | Both |
| `/server [list\|add NAME ADDRESS\|edit NAME\|remove NAME\|cert NAME\|unpin NAME] [-type=soju\|znc\|weechat\|injected] [-nick=NICK] [-join=#a,#b] [-account=NAME] [-password]` | add, edit or remove saved servers, and pin a certificate | Both |
| `/netstatus` | inspect latency, IRCv3 capabilities, connection events, reports and recovery controls | Both |
| `/reconnect` | reconnect this network | Both |
| `/settings [appearance\|chat\|layout\|notifications\|keys\|connections\|sharing\|history\|relay\|access\|web\|weechat\|classic]` | open settings, or jump straight to a section | Both |
| `/save` | save profiles, layout, theme, and other configuration | Both |
| `/theme` | shortcut for /settings appearance | Both |
| `/config [path]` | open config.toml in your editor, or print its path | Desktop |
| `/keybinds` | shortcut for /settings keys | Both |
| `/width [buffers\|nicks N]` | resize a sidebar (10-60 columns), or open layout settings with no arguments | Terminal |
| `/op nickname` | give channel operator status | Both |
| `/deop nickname` | remove channel operator status | Both |
| `/voice nickname` | give voice | Both |
| `/devoice nickname` | remove voice | Both |
| `/kick nickname [reason]` | remove a channel member | Both |
| `/masks` | manage channel bans and exceptions | Both |
| `/ban mask` | add a channel ban | Both |
| `/unban mask` | remove a channel ban | Both |
| `/ctcp nickname VERSION\|PING\|TIME` | query a client | Both |
| `/quit` | quit Irkki | Terminal |
| `//text` | Send text beginning with `/` | Both |

On desktop, `/events` also accepts `grouped`, `individual`, `hidden`, `expand`
and `collapse`.

Encrypted private messages use `/otr`, which the official `otr` script adds.
Install and load it with `/script install otr` and `/script load otr`, then see
[OTR](otr.md).

The official `sysinfo` script adds `/sysinfo [show]` to both clients. It shares
OS, CPU, GPUs, RAM and uptime; `show` previews the summary locally. Install and
load it with `/script install sysinfo` and `/script load sysinfo`.

The official `nowplaying` script adds `/np [show]` to both clients. `/np` shares
the playing artist, title and album; `/np show` previews locally, including
paused tracks. Install and load it with `/script install nowplaying` and
`/script load nowplaying`, then approve the `media` permission.

## Channel discovery and moderation

On desktop, `/list [search]` searches names and topics on the selected network. Small channels are included. Uncheck **Hide joined** to include your own channels. On WeeChat, use `/wc list` for the native list.

Use `/masks` in a connected channel, or right-click a channel on desktop and choose **Channel management**. Choose **Bans** (`+b`), **Ban exceptions** (`+e`) or **Invite exceptions** (`+I`). Search by mask or setter. Click an entry on desktop or select it under **Entries** in the terminal to copy its mask. The setter and time appear when available.

**Add** and **Remove** send the mask in the field to the selected channel immediately. Irkki requests the list again after each change. **Refresh** requests it without making a change. Your IRC server determines which modes and permissions are available. Injected requires a token with `send` access even to request lists. WeeChat provides formatted replies, so translated messages can omit setter or time details in Irkki.

On Injected, run `/whois nick` and then `/userinfo nick` after the reply to see the account, host, channels, idle time and away status supplied by the network. The original replies remain in Server.

## IRC server commands

`/op`, `/deop`, `/voice`, `/devoice`, `/kick`, `/ban`, `/unban` and `/ctcp` work on direct IRC, bouncers, WeeChat Relay and Injected. So do `/mode`, `/invite`, `/notice` and `/away`. A script that registers `/mode`, `/invite`, `/notice` or `/away` takes it over.

On a WeeChat Relay connection, commands Irkki doesn't have itself go to WeeChat. Direct IRC has no `/raw`.
