"""Regenerate launcher artwork with Pillow. The mark follows web/index.html#i-mark."""

from pathlib import Path
from PIL import Image, ImageDraw

HERE = Path(__file__).resolve().parent
image = Image.new("RGBA", (1024, 1024))
draw = ImageDraw.Draw(image)
draw.rounded_rectangle((38, 38, 986, 986), radius=198, fill="#4a5d3a")
ink = "#f4f3ee"


def stroke(points, width=28):
    scaled = [(int(112 + 20 * x), int(112 + 20 * y)) for x, y in points]
    draw.line(scaled, fill=ink, width=width, joint="curve")
    for x, y in scaled:
        r = width // 2
        draw.ellipse((x - r, y - r, x + r, y + r), fill=ink)


stroke([(11, 13), (11, 9), (14, 7), (14, 11)])
stroke([(3, 17), (20, 5), (37, 17)], 34)
stroke([(7, 17), (20, 8), (33, 17), (33, 31), (7, 31), (7, 17)])
stroke([(17, 31), (17, 17), (23, 17), (23, 31)])
for height in (20, 24, 28):
    stroke([(7, height), (17, height)], 24)
    stroke([(23, height), (33, height)], 24)
stroke([(12, 31), (12, 35)])
stroke([(28, 31), (28, 35)])
stroke([(10, 34), (30, 34)])
image.save(HERE / "Stabbur.icns")
image.save(HERE.parent / "web" / "favicon.ico", sizes=[(s, s) for s in (16, 24, 32, 48, 64, 128, 256)])
