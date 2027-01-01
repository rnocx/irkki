#!/usr/bin/env python3
"""Exercise a disposable WeeChat home. Never use a user's saved relay."""
import argparse
import os
from pathlib import Path
import socket
import socketserver
import subprocess
import tempfile
import threading
import time

ROOT = Path(__file__).resolve().parents[1]
HOST = "127.0.0.1"


class IRC(socketserver.StreamRequestHandler):
    """Minimal loopback IRC peer for registration, JOIN and two chat lines."""
    def handle(self):
        def send(*lines):
            self.wfile.write(("\r\n".join(lines) + "\r\n").encode())

        nick = "tester"
        for raw in self.rfile:
            parts = raw.decode().strip().split()
            if not parts:
                continue
            cmd = parts[0].upper()
            if cmd == "CAP" and parts[1] == "LS":
                send(":local CAP * LS :")
            elif cmd == "NICK":
                nick = parts[1].lstrip(":")
            elif cmd == "USER":
                send(f":local 001 {nick} :welcome", f":local 005 {nick} CHANTYPES=# :supported",
                     f":local 422 {nick} :no MOTD")
            elif cmd == "PING":
                send("PONG " + parts[-1])
            elif cmd == "LIST":
                send(f":local 321 {nick} Channel :Users Name",
                     f":local 322 {nick} #tiny 3 :Small channel",
                     f":local 322 {nick} #empty 0 :",
                     f":local 323 {nick} :End of LIST")
            elif cmd == "JOIN":
                send(f":{nick}!test@local JOIN :#scratch",
                     f":local 353 {nick} = #scratch :@alice {nick}",
                     f":local 366 {nick} #scratch :end of names",
                     ":alice!peer@local PRIVMSG #scratch :first test line",
                     ":alice!peer@local PRIVMSG #scratch :second test line")
                self.server.joined.set()
            elif cmd == "QUIT":
                return


def offline(binary, home):
    # Exercise the actual command semantics without opening sockets.
    script = home / "check.lua"
    script.write_text(r'''
weechat.register("check", "Irkki", "1", "GPL3", "read test", "", "")
local b = weechat.buffer_new("scratch", "", "", "", "")
weechat.print(b, "first")
weechat.print(b, "second")
weechat.command(b, "/hotlist add message")
local function listed()
    local items = weechat.infolist_get("hotlist", "", "")
    local found = false
    while weechat.infolist_next(items) == 1 do
        if weechat.infolist_pointer(items, "buffer_pointer") == b then found = true end
    end
    weechat.infolist_free(items)
    return found
end
local before = listed()
weechat.command(b, "/buffer set unread")
weechat.command(b, "/hotlist remove")
local lines = weechat.hdata_pointer(weechat.hdata_get("buffer"), b, "own_lines")
local h = weechat.hdata_get("lines")
local last = weechat.hdata_pointer(h, lines, "last_line")
local read = weechat.hdata_pointer(h, lines, "last_read_line")
local other = weechat.buffer_new("other", "", "", "", "")
weechat.command(b, "/buffer set short_name Irkki test")
assert(weechat.buffer_get_string(b, "short_name") == "Irkki test")
weechat.command(b, "/buffer notify highlight")
assert(weechat.buffer_get_integer(b, "notify") == 1)
weechat.command(b, "/buffer hide")
assert(weechat.buffer_get_integer(b, "hidden") == 1)
weechat.command(b, "/buffer unhide")
assert(weechat.buffer_get_integer(b, "hidden") == 0)
weechat.command(b, "/buffer move 3")
assert(weechat.buffer_get_integer(b, "number") == 3)
weechat.command(b, "/buffer merge 2")
assert(weechat.buffer_get_integer(b, "number") == weechat.buffer_get_integer(other, "number"))
weechat.command(b, "/buffer unmerge")
assert(weechat.buffer_get_integer(b, "number") ~= weechat.buffer_get_integer(other, "number"))
local f = assert(io.open("result", "w"))
f:write(tostring(before), " ", tostring(listed()), " ", tostring(last ~= "" and last == read))
f:close()
''')
    subprocess.run([binary, "-a", "-s", "-d", str(home), "-P", "lua",
                    "-r", "/lua load ./check.lua", "-r", "/quit"],
                   check=True, cwd=home, timeout=15)
    result = (home / "result").read_text()
    if result != "true false true":
        raise RuntimeError(f"hotlist before/after and marker match = {result}")
    print("WeeChat confirmed the read marker, hotlist and buffer controls")


def live(binary, home):
    with socketserver.ThreadingTCPServer((HOST, 0), IRC) as irc:
        irc.daemon_threads = True
        irc.joined = threading.Event()
        threading.Thread(target=irc.serve_forever, daemon=True).start()
        with socket.socket() as sock:
            sock.bind((HOST, 0))
            port = sock.getsockname()[1]
        commands = [
            '/set relay.network.bind_address "127.0.0.1"',
            '/set relay.network.websocket_allowed_origins "^irkki://app$"',
            '/set relay.network.password "testpass"',
            f'/relay add ipv4.api {port}',
            f'/server add fixture {HOST}/{irc.server_address[1]} -notls -autojoin=#scratch',
            '/connect fixture',
        ]
        proc = subprocess.Popen([binary, "-a", "-s", "-d", str(home), "-P", "irc,relay,lua,fset",
                                 "-r", ";".join(commands)], cwd=home)
        try:
            if not irc.joined.wait(15):
                raise RuntimeError("WeeChat did not join the local IRC fixture")
            time.sleep(0.25)
            env = dict(os.environ, IRKKI_RELAY_LIVE=f"{HOST}:{port}")
            subprocess.run(["go", "test", "./internal/relay", "-count=1", "-v",
                            "-run", "^TestLiveRelay$"], env=dict(env, IRKKI_OPTION_FIXTURE=env["IRKKI_RELAY_LIVE"]),
                           cwd=ROOT, check=True, timeout=180)
            subprocess.run(["go", "test", "./internal/session", "-count=1", "-v",
                            "-run", "^TestLiveChannelBrowser$"],
                           env=dict(env, IRKKI_LIST_FIXTURE=env["IRKKI_RELAY_LIVE"]),
                           cwd=ROOT, check=True, timeout=180)
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
            irc.shutdown()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", default="weechat-headless")
    parser.add_argument("--offline", action="store_true", help="only run the Lua marker test")
    args = parser.parse_args()
    binary = str(Path(args.binary).resolve()) if "/" in args.binary else args.binary
    subprocess.run([binary, "--version"], check=True)
    with tempfile.TemporaryDirectory() as home:
        offline(binary, Path(home))
    if not args.offline:
        with tempfile.TemporaryDirectory() as home:
            live(binary, Path(home))
