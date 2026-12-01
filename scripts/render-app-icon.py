"""Render the Android launcher artwork for desktop and the mobile web app."""

from pathlib import Path
import subprocess
import xml.etree.ElementTree as ET


repo = Path(__file__).resolve().parents[1]
res = repo / "android/app/src/main/res"
android = "{http://schemas.android.com/apk/res/android}"

vector = ET.parse(res / "drawable/ic_launcher_foreground.xml").getroot()
background = ET.parse(res / "values/ic_launcher_background.xml").getroot()
color = background.findtext("color[@name='ic_launcher_background']")

# Frame the center 72dp of the 108dp adaptive icon with a desktop mask.
svg = ET.Element("svg", xmlns="http://www.w3.org/2000/svg", viewBox="18 18 72 72")
ET.SubElement(svg, "rect", x="18", y="18", width="72", height="72", rx="16", fill=color)
path_attributes = {
    "pathData": "d",
    "fillColor": "fill",
    "strokeColor": "stroke",
    "strokeWidth": "stroke-width",
    "strokeLineCap": "stroke-linecap",
    "strokeLineJoin": "stroke-linejoin",
}
for path in vector.findall("path"):
    attributes = {
        svg_name: path.attrib[android + android_name]
        for android_name, svg_name in path_attributes.items()
        if android + android_name in path.attrib
    }
    if attributes.get("fill") == "@android:color/transparent":
        attributes["fill"] = "none"
    ET.SubElement(svg, "path", attributes)

ET.indent(svg, space="  ")
svg_bytes = ET.tostring(svg, encoding="utf-8") + b"\n"

pngs = {
    destination: subprocess.run(
        ["rsvg-convert", "--width", str(size), "--height", str(size)],
        input=svg_bytes, stdout=subprocess.PIPE, check=True,
    ).stdout
    for destination, size in {
        "desktop/build/appicon.png": 256,
        "docs/icon-192.png": 192,
        "docs/icon-512.png": 512,
    }.items()
}

(repo / "desktop/build/appicon.svg").write_bytes(svg_bytes)
for destination, content in pngs.items():
    (repo / destination).write_bytes(content)
