#!/usr/bin/env python3
"""
xbox/dns-redirect.py  --  DNS redirect for the Xbox One Roblox client (Radon backend)

The Xbox One client (vendor/XboxClient2016.zip) is a UWP x64 build of Roblox whose
server hostnames are baked into XboxClient.exe:

    api.roblox.com, auth.roblox.com, users.roblox.com,
    www.roblox.com, *.roblox.com, *.robloxlabs.com, ...

This is a tiny, dependency-free DNS server (stdlib only). It answers A queries for
those hostnames with a configurable TARGET IP (default 127.0.0.1, where Radon's web
server listens on port 80), and forwards every other query to a real upstream resolver
so the rest of the machine keeps working.

Result: the Xbox client's traffic to Roblox's API / game / asset hosts is transparently
sent to your Radon web server instead. Radon already implements Game/PlaceLauncher.ashx
(the exact join endpoint the Xbox client calls), so once the DNS points at it the client
joins games hosted by your RCCService.

Run (as admin / root, port 53 needs privilege):
    python3 xbox/dns-redirect.py
    python3 xbox/dns-redirect.py --target 127.0.0.1 --port 53
    python3 xbox/dns-redirect.py --config xbox/dns-config.json

Then point the Xbox client machine's DNS at this server's IP (127.0.0.1 for the same PC),
or just run it on the same PC and set the PC's DNS to 127.0.0.1.

Note (HTTPS): api.roblox.com / auth.roblox.com are HTTPS. If the client refuses a
mismatched cert, prefer the ClientAppSettings.json BaseUrl override shipped in
install-xbox-client.ps1 (sets BaseUrl over plain HTTP) and/or the join.lua config. See
XBOX-README.md for the full decision table.
"""
import argparse
import copy
import json
import os
import socket
import struct
import sys

DEFAULT_CONFIG = {
    # IP the Roblox hostnames resolve to. 127.0.0.1 = this PC (Radon web server).
    "target_ip": "127.0.0.1",
    # Address/port this DNS server binds to.
    "listen": "0.0.0.0",
    "port": 53,
    # Real resolvers used for everything that is NOT a Roblox hostname.
    "upstream": ["8.8.8.8", "1.1.1.1"],
    # Exact hostnames to redirect (case-insensitive).
    "redirect_exact": [
        "roblox.com",
        "www.roblox.com",
        "api.roblox.com",
        "auth.roblox.com",
        "users.roblox.com",
        "assetgame.roblox.com",
        "games.roblox.com",
        "gamepersistence.roblox.com",
        "accountsettings.roblox.com",
        "economy.roblox.com",
        "chat.roblox.com",
        "presence.roblox.com",
        "notifications.roblox.com",
        "develop.roblox.com",
        "setup.rbxcdn.com",
        "rbxcdn.com",
    ],
    # Suffixes to redirect (anything ending in one of these).
    "redirect_suffixes": [
        "roblox.com",
        "robloxlabs.com",
        "rbxcdn.com",
    ],
    # TTL (seconds) for the synthesized A records.
    "ttl": 60,
}


def load_config(path):
    cfg = copy.deepcopy(DEFAULT_CONFIG)
    if path and os.path.isfile(path):
        with open(path, "r", encoding="utf-8") as f:
            user = json.load(f)
        cfg.update({k: v for k, v in user.items() if k in cfg})
    return cfg


def is_redirected(name, cfg):
    name = name.rstrip(".").lower()
    if name in cfg["redirect_exact"]:
        return True
    for suf in cfg["redirect_suffixes"]:
        if name == suf or name.endswith("." + suf):
            return True
    return False


def parse_name(data, off):
    """Parse a DNS label sequence starting at off. Returns (name_str, new_off)."""
    labels = []
    while True:
        length = data[off]
        if length == 0:
            off += 1
            break
        if length & 0xC0:  # compression pointer (not expected in questions)
            off += 2
            break
        off += 1
        labels.append(data[off:off + length].decode("ascii", "replace"))
        off += length
    return ".".join(labels), off


def build_question_name(data, off):
    """Re-encode the name at off as a length-prefixed label sequence (for echoing)."""
    out = bytearray()
    while True:
        length = data[off]
        if length == 0:
            out.append(0)
            off += 1
            break
        if length & 0xC0:
            out += data[off:off + 2]
            off += 2
            break
        out += data[off:off + 1 + length]
        off += 1 + length
    return bytes(out), off


def forward(upstream, query, timeout=5):
    """Forward the raw query to an upstream resolver, return the response bytes."""
    for host in upstream:
        try:
            s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
            s.settimeout(timeout)
            s.sendto(query, (host, 53))
            resp, _ = s.recvfrom(65535)
            s.close()
            return resp
        except Exception:
            continue
    return None


def handle(data, addr, sock, cfg):
    if len(data) < 12:
        return
    txid = data[:2]
    # header: ID(2) FLAGS(2) QDCOUNT(2) ANCOUNT(2) NSCOUNT(2) ARCOUNT(2)
    flags = struct.unpack(">H", data[2:4])[0]
    qdcount = struct.unpack(">H", data[4:6])[0]
    if qdcount == 0:
        return

    off = 12
    qname, off = parse_name(data, off)
    qtype, qclass = struct.unpack(">HH", data[off:off + 4])
    off += 4

    redirected = is_redirected(qname, cfg)

    # A record (type 1) and we are redirecting -> synthesize an answer.
    if redirected and qtype == 1:
        qname_wire, _ = build_question_name(data, 12)
        # Build response: same header (with QR=1, AA=1, RA=1), 1 question, 1 answer.
        ancount = 1
        out_flags = 0x8180  # QR=1, AA=1, RD=1, RA=1
        header = struct.pack(">HHHHHH",
                             struct.unpack(">H", txid)[0], out_flags, 1, ancount, 0, 0)
        question = qname_wire + struct.pack(">HH", qtype, qclass)
        # Answer: name pointer 0xC00C -> the question name, type A, class IN,
        # TTL, rdlength 4, rdata = target IP.
        ip = socket.inet_aton(cfg["target_ip"])
        answer = (b"\xc0\x0c" + struct.pack(">HHIH", 1, 1, cfg["ttl"], 4) + ip)
        sock.sendto(header + question + answer, addr)
        print(f"[redirect] {qname} -> {cfg['target_ip']}  (from {addr[0]})")
        return

    # AAAA or anything else, or not redirected -> forward upstream unchanged.
    resp = forward(cfg["upstream"], data)
    if resp:
        sock.sendto(resp, addr)
        if redirected:
            print(f"[redirect] {qname} (type {qtype}) forwarded to upstream")
    else:
        # Fall back: refuse.
        out_flags = 0x8182  # QR=1, RD=1, RA=1, RCODE=2 (SERVERFAIL)
        header = struct.pack(">HHHHHH",
                             struct.unpack(">H", txid)[0], out_flags, 1, 0, 0, 0)
        qname_wire, _ = build_question_name(data, 12)
        question = qname_wire + struct.pack(">HH", qtype, qclass)
        sock.sendto(header + question, addr)
        print(f"[error] upstream unreachable for {qname}")


def main():
    ap = argparse.ArgumentParser(description="DNS redirect for the Xbox One Roblox client -> Radon")
    ap.add_argument("--config", default=os.path.join(os.path.dirname(os.path.abspath(__file__)), "dns-config.json"))
    ap.add_argument("--target", default=None, help="IP to redirect Roblox hostnames to (overrides config)")
    ap.add_argument("--listen", default=None)
    ap.add_argument("--port", type=int, default=None)
    ap.add_argument("--upstream", default=None, help="comma-separated upstream DNS IPs")
    args = ap.parse_args()

    cfg = load_config(args.config)
    if args.target:
        cfg["target_ip"] = args.target
    if args.listen:
        cfg["listen"] = args.listen
    if args.port:
        cfg["port"] = args.port
    if args.upstream:
        cfg["upstream"] = [x.strip() for x in args.upstream.split(",") if x.strip()]

    sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    try:
        sock.bind((cfg["listen"], cfg["port"]))
    except PermissionError:
        print(f"ERROR: cannot bind {cfg['listen']}:{cfg['port']} (need root/admin for port 53).", file=sys.stderr)
        sys.exit(1)
    except OSError as e:
        print(f"ERROR: bind failed: {e}", file=sys.stderr)
        sys.exit(1)

    print(f"xbox dns-redirect listening on {cfg['listen']}:{cfg['port']}")
    print(f"  Roblox hostnames -> {cfg['target_ip']}")
    print(f"  upstream: {', '.join(cfg['upstream'])}")
    print("  Ctrl+C to stop.")

    try:
        while True:
            data, addr = sock.recvfrom(65535)
            try:
                handle(data, addr, sock, cfg)
            except Exception as e:
                print(f"[warn] handle error: {e}")
    except KeyboardInterrupt:
        print("\nstopped.")
    finally:
        sock.close()


if __name__ == "__main__":
    main()
