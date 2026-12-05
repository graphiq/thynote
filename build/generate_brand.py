"""Export thynote's curled Ink mark for the app, website, and documentation.

Run python build/generate_brand.py (requires Pillow).
The editable source is build/logo.svg.
"""
from __future__ import annotations

from pathlib import Path
import re
import shutil
import xml.etree.ElementTree as ET

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parent.parent
MASTER = ROOT / "build/logo.svg"
INK = "#151012"
ROSE = "#d79aaa"
SIZES = (16, 20, 24, 32, 40, 48, 64, 96, 128, 256)


def svg(path: str, box: str, adaptive: bool = False) -> str:
    style = (
        f"  <style>path{{fill:{INK}}}@media(prefers-color-scheme:dark)"
        f"{{path{{fill:{ROSE}}}}}</style>\n"
        if adaptive else ""
    )
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="{box}">\n'
        f'{style}  <path fill="{INK}" d="{path}"/>\n</svg>\n'
    )


def outline(path: str) -> list[tuple[float, float]]:
    """Sample the master SVG's M/L/Q/Z path for antialiased icon exports."""
    tokens = re.findall(r"[MLQZ]|-?\d+(?:\.\d+)?", path)
    points = []
    index = 0
    current = (0.0, 0.0)
    while index < len(tokens):
        command = tokens[index]
        index += 1
        if command == "Z":
            break
        if command in ("M", "L"):
            current = (float(tokens[index]), float(tokens[index + 1]))
            index += 2
            points.append(current)
        elif command == "Q":
            control = (float(tokens[index]), float(tokens[index + 1]))
            end = (float(tokens[index + 2]), float(tokens[index + 3]))
            index += 4
            for step in range(1, 33):
                t = step / 32
                points.append(tuple(
                    (1 - t) ** 2 * current[axis]
                    + 2 * (1 - t) * t * control[axis]
                    + t ** 2 * end[axis]
                    for axis in (0, 1)
                ))
            current = end
        else:
            raise ValueError(f"Unsupported SVG command: {command}")
    return points


def render(points, width: float, size: int, color: str) -> Image.Image:
    # Render every export directly from the vector, rather than shrinking
    # already-small raster frames or preserving generated edge noise.
    scale = size * 4 / width
    image = Image.new("RGBA", (size * 4, size * 4), (0, 0, 0, 0))
    ImageDraw.Draw(image).polygon(
        [(x * scale, y * scale) for x, y in points], fill=color,
    )
    return image.resize((size, size), Image.Resampling.LANCZOS)


def main() -> None:
    document = ET.parse(MASTER).getroot()
    path = document.find("{http://www.w3.org/2000/svg}path").attrib["d"]
    box = document.attrib["viewBox"]
    width = float(box.split()[2])
    points = outline(path)

    for destination, adaptive in (
        ("site/logo.svg", False), ("site/favicon.svg", True),
        ("frontend/public/logo.svg", True), ("docs/logo.svg", True),
    ):
        (ROOT / destination).write_text(svg(path, box, adaptive), encoding="utf-8")

    for destination, color, size in (
        ("build/appicon.png", ROSE, 1024),
        ("docs/logo.png", INK, 1024),
    ):
        render(points, width, size, color).save(ROOT / destination, optimize=True)

    for destination, color in (
        ("build/windows/icon.ico", ROSE), ("site/favicon.ico", INK),
    ):
        frames = [render(points, width, size, color) for size in SIZES]
        frames[-1].save(
            ROOT / destination, format="ICO", sizes=[(s, s) for s in SIZES],
            append_images=frames[:-1],
        )
    shutil.copyfile(ROOT / "site/favicon.ico", ROOT / "frontend/public/favicon.ico")
    print("Exported the curled Ink SVG, transparent PNGs, and ten-size ICO files.")


if __name__ == "__main__":
    main()
