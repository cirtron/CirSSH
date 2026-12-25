#!/usr/bin/env python3
"""Render build/appicon.png (1024x1024) for CirSSH without external libraries.

Wails turns appicon.png into build/windows/icon.ico when that file is missing.
"""
import math, struct, sys, zlib

N = 1024
C1 = (0x2F, 0x8C, 0xFF)  # top-left
C2 = (0x16, 0xB6, 0xA0)  # bottom-right


def sd_roundrect(x, y, cx, cy, h, r):
    qx = abs(x - cx) - (h - r)
    qy = abs(y - cy) - (h - r)
    return math.hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - r


def sd_capsule(x, y, ax, ay, bx, by, r):
    px, py, vx, vy = x - ax, y - ay, bx - ax, by - ay
    t = max(0.0, min(1.0, (px * vx + py * vy) / (vx * vx + vy * vy)))
    return math.hypot(px - vx * t, py - vy * t) - r


def cov(d):
    return max(0.0, min(1.0, 0.5 - d))


glyph = [
    (290, 330, 470, 512, 50),
    (470, 512, 290, 694, 50),
    (560, 694, 760, 694, 50),
]

rows = []
for y in range(N):
    row = bytearray([0])
    for x in range(N):
        a = cov(sd_roundrect(x + 0.5, y + 0.5, 512, 512, 460, 210))
        if a <= 0:
            row += b"\0\0\0\0"
            continue
        t = (x + y) / (2 * N)
        r, g, b = (C1[i] + (C2[i] - C1[i]) * t for i in range(3))
        d = min(sd_capsule(x + 0.5, y + 0.5, *c) for c in glyph)
        w = cov(d)
        r, g, b = (v + (255 - v) * w for v in (r, g, b))
        row += bytes((int(r), int(g), int(b), int(a * 255)))
    rows.append(bytes(row))

def chunk(tag, data):
    c = tag + data
    return struct.pack(">I", len(data)) + c + struct.pack(">I", zlib.crc32(c) & 0xFFFFFFFF)

png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", N, N, 8, 6, 0, 0, 0))
png += chunk(b"IDAT", zlib.compress(b"".join(rows), 9)) + chunk(b"IEND", b"")
out = sys.argv[1] if len(sys.argv) > 1 else "build/appicon.png"
open(out, "wb").write(png)
print("wrote", out)
