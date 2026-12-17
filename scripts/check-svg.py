from math import isfinite
from pathlib import Path
import re
import xml.etree.ElementTree as ET


ROOT = Path(__file__).resolve().parents[1]
SVG = "http://www.w3.org/2000/svg"
HOME = Path(".next/server/app/index.html")


def parse_xml(markup, source):
    try:
        return ET.fromstring(markup)
    except ET.ParseError as error:
        raise ValueError(f"{source}: invalid XML: {error}") from error


def check_svg(element, source):
    if element.tag != f"{{{SVG}}}svg":
        raise ValueError(f"{source}: expected an svg root in the SVG namespace")
    try:
        view_box = [float(value) for value in re.split(r"\s*,\s*|\s+", element.get("viewBox", "").strip())]
    except ValueError:
        view_box = []
    if len(view_box) != 4 or not all(map(isfinite, view_box)) or min(view_box[2:]) <= 0:
        raise ValueError(f"{source}: viewBox must have four finite numbers and positive dimensions")


def check_artwork():
    expected = {Path("app/icon.svg"), Path("public/observatory-mark.svg")}
    for project in sorted((ROOT / "content/projects").glob("*.mdx")):
        header = re.match(r"\A---[ \t]*\n(.*?)^---[ \t]*$", project.read_text(encoding="utf-8-sig"), re.M | re.S)
        if not header or not re.search(r"""^(['"]?)diagram\1[ \t]*:""", header[1], re.M):
            continue
        slug = re.search(r"""^(['"]?)slug\1[ \t]*:[ \t]*(['"]?)([a-z0-9]+(?:-[a-z0-9]+)*)\2[ \t]*(?:#.*)?$""", header[1], re.M)
        if not slug:
            raise ValueError(f"{project.relative_to(ROOT)}: diagram needs a valid slug")
        expected.add(Path("public/projects") / f"{slug[3]}.svg")

    for path in sorted(expected):
        if not (ROOT / path).is_file():
            raise ValueError(f"{path}: expected SVG artwork is missing")

    files = sorted(path for folder in ("app", "public") for path in (ROOT / folder).rglob("*.svg"))
    for path in files:
        source = path.relative_to(ROOT)
        check_svg(parse_xml(path.read_bytes(), source), source)
    return len(files)


def check_wave():
    if not (ROOT / HOME).is_file():
        raise ValueError(f"{HOME}: missing build output; run npm run build first")
    html = (ROOT / HOME).read_text(encoding="utf-8")
    html = re.sub(r"<!--.*?-->|<script(?=[\s>])[^>]*>.*?</script\s*>", "", html, flags=re.S | re.I)
    waves = list(re.finditer(r"""<svg(?=\s)[^>]*\sclass\s*=\s*(["'])wave-engraving\1[^>]*>.*?</svg\s*>""", html, re.S))
    if len(waves) != 1:
        raise ValueError(f"{HOME}: expected one inline wave-engraving SVG; found {len(waves)}")
    wave = parse_xml(f'<root xmlns="{SVG}">{waves[0].group()}</root>', HOME)[0]
    check_svg(wave, HOME)
    paths = wave.findall(f".//{{{SVG}}}path")
    if not paths or any(not path.get("d", "").strip() for path in paths):
        raise ValueError(f"{HOME}: inline wave needs nonempty paths")


if __name__ == "__main__":
    try:
        count = check_artwork()
        check_wave()
    except (OSError, ValueError) as error:
        raise SystemExit(f"SVG check failed: {error}") from error
    print(f"SVG check passed: {count} authored files and the static inline wave")
