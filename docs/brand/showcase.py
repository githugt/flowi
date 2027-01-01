#!/usr/bin/env python3
"""Builds the styled screenshots in app/docs/images/showcase for the README.

Each picture layers cropped windows (rounded, with a shadow) over soft glows in the brand colours, on a transparent
background, so one file reads well on GitHub's light and dark themes.

    python3 docs/brand/showcase.py      (needs Pillow; run it from the repository root)

The sources are the screenshots in app/docs/images: hero.png is the made-up workspace of `just uidev`, the others are the
example collection in the server build. They show whole windows, so the logo and the workspace's character are in view.
"""
from pathlib import Path

from PIL import Image, ImageChops, ImageDraw, ImageFilter

ROOT = Path(__file__).resolve().parents[2]
SRC = ROOT / "app/docs/images"
OUT = SRC / "showcase"

PINK, AMBER, GREEN, TEAL, SKY, BLUE, PURPLE = (
    "#ff5d98", "#ffb938", "#3ddc84", "#1fd6b4", "#2cc0ff", "#5c92ff", "#b085ff",
)

def load(name, box=None):
    img = Image.open(SRC / name).convert("RGBA")
    return img.crop(box) if box else img


def window(img, width, radius=22):
    """A copy of img at the given width, with rounded corners and a hairline border."""
    h = round(img.height * width / img.width)
    img = img.resize((width, h), Image.LANCZOS)
    mask = Image.new("L", img.size, 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, width - 1, h - 1), radius, fill=255)
    out = Image.new("RGBA", img.size, (0, 0, 0, 0))
    out.paste(img, (0, 0), mask)
    border = Image.new("RGBA", img.size, (0, 0, 0, 0))
    ImageDraw.Draw(border).rounded_rectangle((0, 0, width - 1, h - 1), radius, outline=(255, 255, 255, 46), width=2)
    return Image.alpha_composite(out, border)


def dim(win, amount):
    """Darkens a window that sits behind another, so the front one reads as nearer."""
    shade = Image.new("RGBA", win.size, (10, 12, 18, round(255 * amount)))
    shade.putalpha(ImageChops.multiply(shade.getchannel("A"), win.getchannel("A")))
    return Image.alpha_composite(win, shade)


def backdrop(size, blobs, feather=140):
    """Soft colour glows, faded to nothing at the edges so no straight cut shows on a dark or a light page."""
    layer = Image.new("RGBA", size, (0, 0, 0, 0))
    for (x, y), diameter, colour, alpha in blobs:
        blob = Image.new("RGBA", size, (0, 0, 0, 0))
        r = diameter // 2
        ImageDraw.Draw(blob).ellipse((x - r, y - r, x + r, y + r), fill=colour)
        blob = blob.filter(ImageFilter.GaussianBlur(diameter // 4))
        blob.putalpha(blob.getchannel("A").point(lambda v, a=alpha: round(v * a)))
        layer.alpha_composite(blob)
    ramp = Image.new("L", size, 255)
    d = ImageDraw.Draw(ramp)
    w, h = size
    for i in range(feather):
        v = round(255 * i / feather)
        d.rectangle((i, i, w - 1 - i, h - 1 - i), outline=v)
    layer.putalpha(ImageChops.multiply(layer.getchannel("A"), ramp))
    return layer


def place(canvas, win, xy, shadow=1.0):
    x, y = xy
    sh = Image.new("RGBA", canvas.size, (0, 0, 0, 0))
    solid = Image.new("RGBA", win.size, (0, 0, 0, round(150 * shadow)))
    solid.putalpha(ImageChops.multiply(solid.getchannel("A"), win.getchannel("A")))
    sh.paste(solid, (x, y + 28), solid)
    canvas.alpha_composite(sh.filter(ImageFilter.GaussianBlur(34)))
    canvas.alpha_composite(win, (x, y))


def save(canvas, name):
    OUT.mkdir(parents=True, exist_ok=True)
    canvas.save(OUT / name, optimize=True)
    print(name, canvas.size)


def hero():
    c = backdrop((2000, 1040), [
        ((330, 760), 900, PINK, 0.42), ((1000, 120), 900, PURPLE, 0.42),
        ((1700, 640), 900, SKY, 0.42), ((1000, 980), 800, AMBER, 0.30),
    ])
    place(c, dim(window(load("flow-editor.png"), 1120), 0.3), (830, 70), 0.7)
    place(c, window(load("hero.png"), 1300), (90, 190))
    place(c, window(load("drift-check.png"), 520), (1390, 500))
    save(c, "hero.png")


def flows():
    c = backdrop((1800, 900), [
        ((460, 380), 900, BLUE, 0.42), ((1480, 640), 800, PURPLE, 0.42), ((1000, 60), 600, TEAL, 0.24),
    ])
    place(c, window(load("flow-editor.png"), 1300), (70, 40))
    place(c, window(load("drift-check.png"), 520), (1230, 330))
    save(c, "flows.png")


def serving():
    c = backdrop((1800, 1100), [
        ((460, 340), 900, TEAL, 0.40), ((1400, 640), 800, AMBER, 0.40), ((1500, 60), 500, GREEN, 0.22),
    ])
    place(c, dim(window(load("replayer.png"), 1160), 0.2), (30, 30))
    place(c, window(load("scheduler.png"), 1160), (610, 390))
    save(c, "serving.png")


def governance():
    c = backdrop((1800, 960), [
        ((520, 360), 900, PINK, 0.38), ((1400, 700), 800, GREEN, 0.38), ((1500, 80), 500, SKY, 0.24),
    ])
    place(c, window(load("collection-status.png"), 1250), (40, 30))
    place(c, window(load("blueprints.png"), 560), (1190, 250))
    place(c, window(load("env-compare.png"), 940), (160, 690))
    save(c, "governance.png")


if __name__ == "__main__":
    hero()
    flows()
    serving()
    governance()
