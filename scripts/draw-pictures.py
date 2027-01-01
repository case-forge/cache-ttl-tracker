#!/usr/bin/env python3
"""Draw the README's four pictures from the program's own output. Needs Go and Pillow.

    python3 scripts/draw-pictures.py

Each line is what `statusline` prints for a made-up session. Only the time of day is changed, so that one
picture follows one cache: every line of it names the same expiry.
"""
import datetime as dt
import json
import os
import re
import subprocess
import tempfile
import time
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parents[1]
FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono{}.ttf"
COLOURS = {"31": (241, 76, 76), "32": (13, 188, 121), "33": (229, 229, 16)}
MODELS = {"Opus 5.6": "claude-opus-5-6", "Sonnet 5.6": "claude-sonnet-5-6", "Haiku 5.5": "claude-haiku-5-5", "Fable 5.2": "claude-fable-5-2"}
# The older one is for the rewrite sizes: it counts against the whole 1M window, where the newer assumes 400K.
NOW, WHOLE_WINDOW = "2.1.358", "2.1.290"
SIZE = 26


def stamp(t):
    return dt.datetime.fromtimestamp(t, dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%fZ")


def line(binary, model, age=3, context=300, ttl="1h", rewrote=0, cause=None, after_cold=0, version=NOW, compacted=False, new=False, was=None):
    """One status line: `age` seconds since the cache was used, sizes in thousands of tokens."""
    with tempfile.TemporaryDirectory() as home:
        state = Path(home, ".claude", "cache-ttl-tracker")
        state.mkdir(parents=True)
        at, records = time.time() - age, []
        if not new:
            usage = {"input_tokens": 3, "cache_creation_input_tokens": rewrote * 1000, "cache_read_input_tokens": 0 if rewrote else context * 1000, "output_tokens": 5}
            records = [{"type": "user", "timestamp": stamp(at - 1), "message": {"role": "user", "content": "hello"}},
                       {"type": "assistant", "timestamp": stamp(at), "message": {"id": "m", "role": "assistant", "model": MODELS[was or model], "usage": usage}}]
            (state / "demo.json").write_text(json.dumps({"last_message_utc": stamp(at), "answered": True}))
        if compacted:
            records.append({"type": "user", "isCompactSummary": True, "timestamp": stamp(at), "message": {"role": "user", "content": "summary"}})
        transcript = Path(home, "t.jsonl")
        transcript.write_text("".join(json.dumps(r) + "\n" for r in records))
        payload = {"session_id": "demo", "version": version, "transcript_path": str(transcript), "cwd": home,
                   "model": {"id": MODELS[model], "display_name": model}, "context_window": {"context_window_size": 1_000_000}}
        if not new:
            cache = {"ttl": ttl, "expires_at": int(at + (3600 if ttl == "1h" else 300))}
            if cause:
                cache.update(last_miss_at=int(at), last_miss_cause={"causes": [cause]})
            if after_cold:
                cache["recache_tokens_if_cold"] = after_cold * 1000
            payload["prompt_cache"] = cache
        out = subprocess.run([binary, "statusline"], input=json.dumps(payload), capture_output=True, text=True, check=True, env={"HOME": home, "PATH": os.environ["PATH"]})
        return out.stdout.rstrip("\n")


def draw(name, clock, lines):
    lines = [re.sub(r"(cold by|since|compacts) \d\d:\d\d", rf"\1 {clock}", s) for s in lines]
    fonts = [ImageFont.truetype(FONT.format(w), SIZE) for w in ("", "-Bold")]
    cell = fonts[0].getlength("M")
    longest = max(len(re.sub(r"\x1b\[\d+m", "", s)) for s in lines)
    image = Image.new("RGB", (int(longest * cell) + 52, len(lines) * 41 + 26), (30, 30, 30))
    pen = ImageDraw.Draw(image)
    for row, text in enumerate(lines):
        x, colour, bold, dim = 26, None, False, False
        for part in re.split(r"(\x1b\[\d+m)", text):
            code = re.fullmatch(r"\x1b\[(\d+)m", part)
            if not code:
                pen.text((x, 16 + row * 41), part, font=fonts[bold], fill=COLOURS.get(colour) or ((128, 128, 128) if dim else (204, 204, 204)))
                x += cell * len(part)
            elif code[1] == "0":
                colour, bold, dim = None, False, False
            elif code[1] == "1":
                bold = True
            elif code[1] == "2":
                dim = True
            else:
                colour = code[1]
    image.save(ROOT / "docs" / name, optimize=True)


def main():
    with tempfile.TemporaryDirectory(dir=ROOT / "bin") as built:
        binary = os.path.join(built, "tracker")
        subprocess.run(["go", "build", "-o", binary, "./cmd/cache-ttl-tracker"], cwd=ROOT, check=True)

        def lines(model, *rows, **same):
            return [line(binary, model, **{**same, **row}) for row in rows]

        ages = lambda *seconds: [{"age": s} for s in seconds]
        draw("statusline-1-cache-ageing-1h.png", "15:05", lines("Opus 5.6", *ages(12, 1200, 1961, 2880, 3450), {"age": 4320, "after_cold": 160}, context=160))
        draw("statusline-2-idle-compaction-1m.png", "14:59", lines("Sonnet 5.6", *ages(12, 1200, 1870, 2640, 3030), {"age": 134, "compacted": True}, context=210))
        draw("statusline-3-five-minute-ttl.png", "14:10", lines("Haiku 5.5", *ages(35, 90, 140, 215, 260), {"age": 465, "after_cold": 150}, context=150, ttl="5m"))
        sizes = [(120, None), (305, "tools_changed"), (535, "system_prompt_changed"), (639, "likely_server_side"), (915, "ttl_expired_1h")]
        draw("statusline-4-rewrite-cost.png", "15:05",
             lines("Fable 5.2", {"new": True}, *[{"rewrote": n, "context": n, "cause": c} for n, c in sizes], version=WHOLE_WINDOW)
             + lines("Haiku 5.5", {"age": 60, "context": 560, "was": "Fable 5.2"}, version=WHOLE_WINDOW))


if __name__ == "__main__":
    main()
