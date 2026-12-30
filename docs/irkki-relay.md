# Irkki Relay API

Connect a second Irkki terminal to a running terminal. Only the host needs an upstream IRC, bouncer, Injected API or WeeChat connection. The guest can follow channels and send plain text as the host. Selecting a buffer and reading messages on the guest leave the host's selection and unread counts alone.

**This preview grants access to all eligible channels.** Anyone with the relay password can read their recent messages, topics and nicklists and send as you in writable channels. Private conversations, terminal status, remote Irkki sessions, scripts and saved history are excluded. There are no per-channel permissions. Use a separate password and share it only with someone who should have that access.

The relay starts disabled. The host needs a regular build. A `noweb` build can be a guest. This is Irkki's own API, separate from the [web client](web.md) and WeeChat's API.

## Try it locally

In the host terminal, enter each command separately.

~~~text
/relay add api 9000
/relay password
/relay start
/relay status
~~~

Enter a password of 12 to 1024 bytes in the masked form. The host saves an Argon2id verifier in the selected credential store. The listener binds to `127.0.0.1` by default. Keep the terminal running.

In a second terminal, save a connection called `home`. Enter the relay password in the form and wait for confirmation before connecting.

~~~text
/remote add home http://127.0.0.1:9000
/remote connect home
~~~

Choose a channel in the buffer list. Send a normal line of text. The relay rejects slash commands and multiline input. The guest saves the address and password together in its OS keychain or encrypted vault. Use `/vault unlock` first if needed.

## Choose a transport

**HTTP transmits the password, session token and chat in cleartext.** Anyone who can observe or modify an unprotected connection can read or alter it. Both endpoints require an explicit `-allow-plain` for HTTP outside loopback. Use a trusted encrypted tunnel or HTTPS for traffic between machines.

### HTTPS

Use a certificate chain trusted by the guest and a matching PEM private key. Replace the example paths and address with the host's own. Paths must have no spaces. The host uses TLS 1.3.

~~~text
/relay add tls.api 9000 /path/fullchain.pem /path/key.pem 192.0.2.10
/relay start
~~~

On the guest, use the DNS name covered by the certificate.

~~~text
/remote add home https://irc.example.com:9000
/remote connect home
~~~

The guest checks the certificate and hostname and refuses redirects. It never switches to HTTP after a TLS failure. For a reverse proxy, keep the listener on loopback, terminate TLS at the proxy, and forward the API paths, authorization and WebSocket upgrade headers. Keep credentials and request bodies out of logs.

### SSH

Keep the loopback configuration from the local example. On the guest machine, run this in a shell with a verified SSH destination. Leave it open.

~~~sh
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:9001:127.0.0.1:9000 my-host
~~~

Connect the guest terminal to `http://127.0.0.1:9001`. The SSH connection protects the traffic between the two machines.

### Tailscale or WireGuard

Bind only to the host's tunnel IP. Restrict access to trusted devices in the tunnel's access rules or firewall. Replace the example IP on both ends. The tunnel provides encryption in this configuration.

~~~text
/relay add api 9000 100.64.1.2 -allow-plain
/relay start
~~~

~~~text
/remote add home http://100.64.1.2:9000 -allow-plain
/remote connect home
~~~

## Disconnect and change access

- `/remote disconnect home` closes the guest connection. `/remote connect home` uses its saved login. `/remote remove home` disconnects and deletes that login.
- `/relay stop` shuts down the listener and invalidates its tokens. Guests may try to reconnect when the host returns. To revoke a saved password, change it with `/relay password` before restarting. Update the guest with `/remote add` again.
- Stop the relay before changing its listener. The host remembers the password across restarts. Repeat `/relay add` and `/relay start` after restarting Irkki. Locking the host vault stops the listener.
- The guest retries interrupted connections and stops on a rejected password. It never automatically resends a chat message. If a send fails, check the channel before trying again.

## API v1

The API uses JSON at the root of the configured origin. Pass the session token in the `Authorization: Bearer TOKEN` header. Tokens expire after 12 hours or when the listener stops. Keep tokens out of URLs. Browser cookies are rejected.

| Request | Purpose |
| --- | --- |
| `POST /api/v1/login` | HTTP Basic authentication with username `irkki` and the relay password. Returns a JSON `token`. Ten failed attempts in a minute temporarily block login across the listener. |
| `GET /api/v1/state` | Returns `epoch`, `revision` and `buffers`. Each buffer includes network and group IDs, ID, send target, server, name, topic, own nick, members and up to 100 lines. The response is limited to 8 MiB. |
| `GET /api/v1/live` | Upgrade to WebSocket with the bearer header and `Origin: https://relay.irkki.invalid`. The server sends JSON revision notices, including an initial notice and idle heartbeats. Fetch state on a newer revision. |
| `POST /api/v1/send` | Send a JSON object with `network`, `buffer`, `target` and `text`. Returns 204 on success. A zero target means read-only. A stale target or failed send returns 409. |

Treat each state response as a complete replacement. Use the buffer's `id` as `buffer` and copy its current `network` and `target` exactly. Discard old IDs on a new epoch. An example request body follows.

~~~json
{"network":1,"buffer":2,"target":4,"text":"Hello from the second terminal"}
~~~
