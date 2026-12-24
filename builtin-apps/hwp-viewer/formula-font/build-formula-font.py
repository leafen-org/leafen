#!/usr/bin/env python3
"""Makes LeafenFormula.woff2, the font a Hangul document's formulas are drawn with.

rhwp writes a formula's letters, digits and signs in Hancom's own formula fonts (HyhwpEQ, HancomEQN), by the private
code points those have them at. No one but Hancom may hand those fonts out, so where they aren't installed each letter
was drawn as a box. This is Latin Modern Math (GUST Font License), which rhwp draws the rest of a formula with, cut to
what formulas are written with and answering at those code points too: rhwp places each letter by the original's own
widths, which are near Latin Modern Math's.

    python3 -m venv <folder> && <folder>/bin/pip install 'fonttools[woff]==4.69.1'
    <folder>/bin/python build-formula-font.py <LatinModernMath-Regular.woff2 of rhwp's tag, in assets/fonts>

build-rhwp.mjs puts it with the studio's fonts.
"""
import sys
from hashlib import sha256
from pathlib import Path

from fontTools import subset
from fontTools.misc.transform import Transform
from fontTools.pens.t2CharStringPen import T2CharStringPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont

SOURCE_SHA256 = "b11060f37967c090457580275129d0d7da1d5fbfc82b04e78c91aa31977f547c"
NAME = "Leafen Formula"
here = Path(__file__).resolve().parent
source = Path(sys.argv[1])
if sha256(source.read_bytes()).hexdigest() != SOURCE_SHA256:
    sys.exit(f"{source} isn't the Latin Modern Math 1.959 rhwp v0.9.2 carries")

# What stands at the private code points rhwp writes: another character's glyph.
private = {}
for at in range(26):
    # The capitals upright, which rhwp slants itself; the small letters already slanted (h has a code point of its own).
    private[0xE000 + at] = ord("A") + at
    private[0xE0E5 + at] = 0x210E if at == 7 else 0x1D44E + at
for at in range(1, 10):
    private[0xE033 + at] = ord("0") + at
private.update({0xE03D: ord("0"), 0xE042: ord("%"), 0xE044: ord("("), 0xE045: ord(")"), 0xE046: 0x2212, 0xE047: ord("="),
                0xE048: ord("+"), 0xE04D: ord("|"), 0xE04F: ord(":"), 0xE050: ord("'"), 0xE052: ord(","), 0xE053: ord("."),
                0xE055: ord("<"), 0xE056: ord(">")})
# A sum and a product are as large as a capital there, drawn larger by rhwp.
private.update({0xE067: 0x3A3, 0xE068: 0x3A0})
for at, letter in enumerate("ΑΒΓΔΕΖΗΘΙΚΛΜΝΞΟΠΡΣΤΥΦΧΨΩ"):
    private[0xE085 + at] = ord(letter)
for at, letter in enumerate("αβγδεζηθικλμνξοπρστυφχψω"):
    private[0xE09D + at] = 0x1D6FC + ord(letter) - 0x3B1
# A long arrow's parts, half an em wide each: its left head, a length of it, its right head.
ARROW = {0xE058: ("arrowboth.lft", 96), 0xE059: None, 0xE05A: ("arrowboth.rt", 404 - 499)}

font = TTFont(source)
shown = font.getBestCmap()
ranges = [(0x20, 0x17F), (0x370, 0x3FF), (0x2000, 0x23FF), (0x25A0, 0x27FF), (0x1D434, 0x1D49B), (0x1D6E2, 0x1D755)]
kept = {code for first, last in ranges for code in range(first, last + 1) if code in shown}
# The arrow's parts, drawn before the cut leaves their glyphs out.
glyphs = font.getGlyphSet()
charstrings = font["CFF "].cff.topDictIndex[0].CharStrings
parts = {}
for code, part in ARROW.items():
    pen = T2CharStringPen(500, glyphs)
    if part:
        glyphs[part[0]].draw(TransformPen(pen, Transform(1, 0, 0, 1, part[1], 0)))
    else:
        for step, point in (("moveTo", (0, 230)), ("lineTo", (500, 230)), ("lineTo", (500, 270)), ("lineTo", (0, 270))):
            getattr(pen, step)(point)
        pen.closePath()
    parts[code] = pen
# Each takes the place of a glyph the cut keeps nothing of: its arrow's own.
places = {0xE058: "arrowboth.lft", 0xE059: "arrowboth.ex", 0xE05A: "arrowboth.rt"}
for code, pen in parts.items():
    name = places[code]
    old = charstrings[name]
    charstrings[name] = pen.getCharString(private=old.private, globalSubrs=old.globalSubrs)
    font["hmtx"][name] = (500, 0)
for table in font["cmap"].tables:
    if not table.isUnicode():
        continue
    for code, letter in private.items():
        table.cmap[code] = shown[letter]
    for code, name in places.items():
        table.cmap[code] = name

options = subset.Options()
options.layout_features = []
options.drop_tables += ["MATH", "GDEF", "GPOS", "GSUB", "FFTM"]
options.hinting = False
options.notdef_outline = True
options.name_IDs = ["*"]
cut = subset.Subsetter(options)
cut.populate(unicodes=kept | private.keys() | places.keys())
cut.subset(font)

# A changed font has a name of its own, as its license asks.
plain = NAME.replace(" ", "")
for record in font["name"].names:
    said = {1: NAME, 3: f"1.959;{plain}", 4: NAME, 6: plain, 16: NAME}.get(record.nameID)
    if said:
        record.string = said
cff = font["CFF "].cff
cff.fontNames = [plain]
top = cff.topDictIndex[0]
top.FamilyName, top.FullName = NAME, NAME
font.flavor = "woff2"
font["head"].modified = font["head"].created
font.recalcTimestamp = False
made = here / "LeafenFormula.woff2"
font.save(made)
print(made, made.stat().st_size, sha256(made.read_bytes()).hexdigest())
