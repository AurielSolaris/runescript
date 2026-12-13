"""Render measured timings with Pillow and FFmpeg. Run from this directory."""
import json
from functools import lru_cache
from pathlib import Path
from statistics import median
import subprocess

from PIL import Image, ImageDraw, ImageFont, ImageFilter

data = json.loads(Path("rs.json").read_text()) | json.loads(Path("comparisons.json").read_text())
fib = Path.cwd().name == "fibonacci"
if fib:
    times = {k: v["mean_ms"] for k, v in data.items()}
    title = "Recursive Fibonacci"
    if any(row["result"] != 46368 for row in data.values()):
        raise ValueError("Run measure.py for fibonacci(24) before rendering")
    subtitle = "fibonacci(24)    /    Result 46,368"
    footer = "Mean per call  /  1 s warmup + 2 s budget  /  Core Ultra 7 155H"
else:
    times = {k: median(v) for k, v in data.items()}
    title = "Levenshtein distance"
    subtitle = "72 words    /    2,556 pairs    /    Sum 554,324"
    footer = "distances() only  /  1 warmup per process  /  Core Ultra 7 155H"
order = sorted(times, key=times.get)
colors = {
    "Java": "#DB5340", "C": "#4578B7", "C++": "#253F80", "JavaScript · Bun": "#F09642",
    "JavaScript · Node": "#479958", "PHP": "#8175C2", "Python": "#E7AD11",
    "RS-ASM": "#1162ED", "RS-JS · Bun": "#0089A8", "RS-JS · Node": "#0754C7",
    "RS-VM · Closure": "#693AD7", "RS-VM · Register": "#BE4487",
}
ink, gray, blue = "#13223A", "#52637A", "#155DD7"
logo = Image.open("../../assets/runescript-icon.png").convert("RGBA")

@lru_cache(None)
def font(size, mono=False):
    family = "JetBrains Mono:style=Medium" if mono else "Inter:style=Bold"
    path = subprocess.check_output(["fc-match", "-f", "%{file}", family]).decode()
    return ImageFont.truetype(path, size)

def label(d, x, y, value, size, color=ink, mono=False, anchor="lm"):
    d.text((x, y), value, font=font(size, mono), fill=color, anchor=anchor)

def ball(color, r):
    img = Image.new("RGBA", (12*r, 12*r))
    ImageDraw.Draw(img).ellipse((2*r, 2*r+12, 10*r, 10*r+12), fill="#03183845")
    img = img.filter(ImageFilter.GaussianBlur(12))
    d = ImageDraw.Draw(img)
    d.ellipse((2*r, 2*r, 10*r, 10*r), fill=color, outline="white", width=6)
    return img.resize((3*r, 3*r), Image.Resampling.LANCZOS)

def slowdown(focus):
    if fib:
        return 500 if focus else 4000
    return 1 if focus else 5

def chart(focus):
    canvas = Image.new("RGB", (1920, 1080), "#F5F7FB")
    d = ImageDraw.Draw(canvas)
    canvas.paste(logo, (65, 36), logo)
    label(d, 146, 67, "RuneScript", 40)
    label(d, 416, 67, title, 40, gray)
    label(d, 1852, 66, "RUNESCRIPT TARGETS" if focus else "ALL LANGUAGES",
          24, blue, True, "rm")
    scale = slowdown(focus)
    label(d, 70, 142, subtitle, 24, gray, True)
    label(d, 1850, 142, "One crossing = one run    /    " + ("Real time" if scale == 1 else f"{scale:,}× slower than real time"),
          24, gray, True, "rm")
    items = [k for k in order if not focus or k.startswith("RS-")]
    gap = 792 / len(items)
    tracks = []
    for i, name in enumerate(items):
        y = round(183 + gap*(i+.5))
        rs = name.startswith("RS-")
        color = colors[name]
        h = 52 if focus else 30
        d.rounded_rectangle((66,y-h,672,y+h), 10, fill=ink if rs else "#E4EAF2")
        if rs:
            icon = logo.resize((46,46), Image.Resampling.LANCZOS)
            d.rounded_rectangle((77,y-24,125,y+24), 8, fill="white")
            canvas.paste(icon,(78,y-23),icon)
        else:
            label(d, 102, y, f"{i+1:02}", 23, gray, True, "mm")
        label(d, 145, y, name, 32 if focus else 28, "white" if rs else ink)
        label(d, 648, y, f"{times[name]:,.3f} ms" if fib else f"{times[name]:,.1f} ms", 28 if focus else 25,
              "#BBD9FF" if rs else gray, True, "rm")
        d.line((744,y,1810,y), fill="#CDD6E4", width=3)
        for j in range(5):
            x = round(744+1066*j/4)
            tick = 14 if j in (0,4) else 6
            d.line((x,y-tick,x,y+tick), fill="#AAB9CE", width=3)
        tracks.append((y,ball(color,38 if focus else 26),times[name]*scale/1000))
    d.line((68,991,1852,991), fill="#CBD4E2", width=2)
    label(d, 70, 1032, footer, 21, gray, True)
    label(d, 1850, 1032, "Register mode allows closure fallback" if focus else "RS-JS = RuneScript compiled to JavaScript",
          21, blue, True, "rm")
    return canvas, tracks

def frame(scene, seconds):
    base, tracks = scene
    out = base.copy()
    for y, icon, duration in tracks:
        phase = max(0, seconds-.6) / duration % 2
        x = round(744+1066*(1-abs(phase-1)))
        r = icon.width//2
        out.paste(icon,(x-r,y-r),icon)
    return out

if __name__ == "__main__":
    for focus, filename in [(False, "All-Languages.mp4"), (True, "RuneScript.mp4")]:
        scene = chart(focus)
        frame(scene, 7).resize((960, 540), Image.Resampling.LANCZOS).save(Path(filename).with_suffix(".png"))
        seconds = 1.6 + slowdown(focus)*max(
            v for k,v in times.items() if focus or not k.startswith("RS-VM")
        )/1000
        seconds = max(20, seconds)
        args = "ffmpeg -loglevel error -y -f rawvideo -pix_fmt rgb24 -s 1920x1080 -r 30 -i - -c:v libx264 -preset veryfast -crf 15 -pix_fmt yuv420p -movflags +faststart"
        with subprocess.Popen(args.split()+[filename], stdin=subprocess.PIPE) as encoder:
            for i in range(round(seconds*30)):
                encoder.stdin.write(frame(scene, i/30).tobytes())
            encoder.stdin.close()
            if encoder.wait():
                raise SystemExit("Encoding failed")
