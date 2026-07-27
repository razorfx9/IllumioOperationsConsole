from __future__ import annotations

import math
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter


ROOT = Path(__file__).resolve().parent
SCALE = 3
SIZE = 1024
CANVAS = SIZE * SCALE
CENTER = CANVAS // 2


def scaled(value: float) -> int:
    return round(value * SCALE)


def point(radius: float, angle: float) -> tuple[int, int]:
    radians = math.radians(angle)
    return (
        round(CENTER + scaled(radius) * math.cos(radians)),
        round(CENTER + scaled(radius) * math.sin(radians)),
    )


image = Image.new("RGBA", (CANVAS, CANVAS), (7, 4, 2, 255))
background = ImageDraw.Draw(image, "RGBA")
for radius in range(scaled(720), 0, -scaled(8)):
    fraction = radius / scaled(720)
    warmth = round(13 * (1 - fraction))
    background.ellipse(
        (CENTER - radius, CENTER - radius, CENTER + radius, CENTER + radius),
        fill=(7 + warmth, 4 + warmth // 2, 2, 255),
    )

scope_radius = scaled(398)
scope_box = (
    CENTER - scope_radius,
    CENTER - scope_radius,
    CENTER + scope_radius,
    CENTER + scope_radius,
)

glow = Image.new("RGBA", image.size, (0, 0, 0, 0))
glow_draw = ImageDraw.Draw(glow, "RGBA")
glow_draw.ellipse(scope_box, outline=(255, 145, 14, 175), width=scaled(24))
glow = glow.filter(ImageFilter.GaussianBlur(scaled(20)))
image = Image.alpha_composite(image, glow)

draw = ImageDraw.Draw(image, "RGBA")
draw.ellipse(scope_box, fill=(11, 7, 3, 232), outline=(255, 159, 28, 255), width=scaled(18))

for radius, alpha, width in ((132, 95, 5), (264, 88, 5), (350, 65, 3)):
    value = scaled(radius)
    draw.ellipse(
        (CENTER - value, CENTER - value, CENTER + value, CENTER + value),
        outline=(185, 95, 14, alpha),
        width=scaled(width),
    )

axis = (157, 78, 10, 95)
draw.line((CENTER - scope_radius, CENTER, CENTER + scope_radius, CENTER), fill=axis, width=scaled(3))
draw.line((CENTER, CENTER - scope_radius, CENTER, CENTER + scope_radius), fill=axis, width=scaled(3))

for angle in range(0, 360, 15):
    outer = point(398, angle)
    inner_radius = 366 if angle % 45 else 346
    inner = point(inner_radius, angle)
    draw.line((*inner, *outer), fill=(255, 164, 35, 185 if angle % 45 else 235), width=scaled(5 if angle % 45 else 8))

sweep = Image.new("RGBA", image.size, (0, 0, 0, 0))
sweep_draw = ImageDraw.Draw(sweep, "RGBA")
for start, end, alpha in ((298, 344, 16), (316, 344, 30), (330, 344, 52)):
    sweep_draw.pieslice(scope_box, start=start, end=end, fill=(255, 153, 24, alpha))
sweep = sweep.filter(ImageFilter.GaussianBlur(scaled(5)))
image = Image.alpha_composite(image, sweep)
draw = ImageDraw.Draw(image, "RGBA")
draw.line((CENTER, CENTER, *point(388, 344)), fill=(255, 189, 82, 245), width=scaled(8))

contacts = ((252, 308, 15), (194, 139, 12), (306, 62, 10), (116, 221, 8))
contact_glow = Image.new("RGBA", image.size, (0, 0, 0, 0))
contact_glow_draw = ImageDraw.Draw(contact_glow, "RGBA")
for radius, angle, dot_radius in contacts:
    x, y = point(radius, angle)
    dot = scaled(dot_radius)
    contact_glow_draw.ellipse((x - dot * 2, y - dot * 2, x + dot * 2, y + dot * 2), fill=(255, 171, 48, 190))
contact_glow = contact_glow.filter(ImageFilter.GaussianBlur(scaled(14)))
image = Image.alpha_composite(image, contact_glow)
draw = ImageDraw.Draw(image, "RGBA")
for radius, angle, dot_radius in contacts:
    x, y = point(radius, angle)
    dot = scaled(dot_radius)
    draw.ellipse((x - dot, y - dot, x + dot, y + dot), fill=(255, 216, 143, 255), outline=(255, 159, 28, 255), width=scaled(3))

center_dot = scaled(14)
draw.ellipse(
    (CENTER - center_dot, CENTER - center_dot, CENTER + center_dot, CENTER + center_dot),
    fill=(255, 194, 94, 255),
    outline=(255, 230, 177, 255),
    width=scaled(3),
)

image = image.resize((SIZE, SIZE), Image.Resampling.LANCZOS)
image.save(ROOT / "appicon.png", optimize=True)
image.save(
    ROOT / "windows" / "icon.ico",
    format="ICO",
    sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)],
)
print("Generated Illumio Operations Console radar appicon.png and windows/icon.ico")
