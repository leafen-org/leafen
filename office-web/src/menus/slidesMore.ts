// PowerPoint files' menu lines past slides.ts, as Google Slides' where
// DeckCraft has a command for them: Insert › Shape's four galleries and
// Line's arrow, Format › Text's character spacing and colours, paragraph
// spacing, list options and arrowheads, Slide › Move slide, Arrange › Image,
// Tools › Spelling and Preferences.
import type { MessageKey } from "../i18n";
import { named, runs, under, type Do, type Doing, type Here, type Line } from "./types";

/** Where a shape put in from a menu stands: the middle of a wide slide, in points. */
const middle = (width: number, height: number) => [480 - width / 2, 270 - height / 2, width, height];
const shapeLine = (preset: string): Line => ({ label: `preset.${preset}` as MessageKey, do: (doing) => doing.run("shape.insert", { preset, rect: middle(160, 100) }) });
/** Insert › Shape, as the original's four galleries: shapes, arrows, callouts and equation shapes, by the presets Office keeps them as. */
const galleries: [MessageKey, string[]][] = [
  ["shape.shapes", [
    "rect", "roundRect", "snip1Rect", "snip2SameRect", "snip2DiagRect", "snipRoundRect", "round1Rect", "round2SameRect", "round2DiagRect", "ellipse",
    "triangle", "rtTriangle", "parallelogram", "trapezoid", "diamond", "pentagon", "hexagon", "heptagon", "octagon", "decagon", "dodecagon", "pie",
    "arc", "chord", "teardrop", "frame", "halfFrame", "corner", "diagStripe", "plus", "plaque", "can", "cube", "bevel", "donut", "noSmoking",
    "blockArc", "foldedCorner", "smileyFace", "heart", "lightningBolt", "sun", "moon", "cloud", "flowChartProcess", "flowChartAlternateProcess",
    "flowChartDecision", "flowChartInputOutput", "flowChartPredefinedProcess", "flowChartInternalStorage", "flowChartDocument",
    "flowChartMultidocument", "flowChartTerminator", "flowChartPreparation", "flowChartManualInput", "flowChartManualOperation",
    "flowChartConnector", "flowChartOffpageConnector", "flowChartPunchedCard", "flowChartPunchedTape", "flowChartSummingJunction", "flowChartOr",
    "flowChartCollate", "flowChartSort", "flowChartExtract", "flowChartMerge", "flowChartOnlineStorage", "flowChartDelay", "flowChartMagneticTape",
    "flowChartMagneticDisk", "flowChartMagneticDrum", "flowChartDisplay"
  ]],
  ["shape.arrows", [
    "rightArrow", "leftArrow", "upArrow", "downArrow", "leftRightArrow", "upDownArrow", "quadArrow", "leftRightUpArrow", "bentArrow", "uturnArrow",
    "leftUpArrow", "bentUpArrow", "curvedRightArrow", "curvedLeftArrow", "curvedUpArrow", "curvedDownArrow", "stripedRightArrow",
    "notchedRightArrow", "homePlate", "chevron", "rightArrowCallout", "downArrowCallout", "leftArrowCallout", "upArrowCallout",
    "leftRightArrowCallout", "quadArrowCallout"
  ]],
  ["shape.callouts", [
    "irregularSeal1", "irregularSeal2", "star4", "star5", "star6", "star7", "star8", "star10", "star12", "star16", "star24", "star32", "ribbon2",
    "ribbon", "ellipseRibbon2", "ellipseRibbon", "verticalScroll", "horizontalScroll", "wave", "doubleWave", "wedgeRectCallout",
    "wedgeRoundRectCallout", "wedgeEllipseCallout", "cloudCallout"
  ]],
  ["shape.equation", [
    "mathPlus", "mathMinus", "mathMultiply", "mathDivide", "mathEqual", "mathNotEqual", "bracketPair", "bracePair", "leftBracket", "rightBracket",
    "leftBrace", "rightBrace"
  ]],
];
export const shapeGalleries: Line[] = galleries.map(([label, presets]) => under(label, presets.map(shapeLine)));

/** Insert › Line's Arrow: a straight line with an arrowhead at its end. */
export const arrowLine: Line = {
  label: "shape.arrow", finishing: ["shape.line"],
  do: async (doing) => {
    await doing.run("shape.insert", { preset: "straightConnector1", rect: middle(200, 0) });
    await doing.run("shape.line", { tail: "triangle" });
  },
};

/** Format › Text › Character spacing, as the original's: four steps in points, and a custom one. */
export const characterSpacing: Line = under("format.characterSpacing", [
  ...[6, 3, 0, -1.5].map((pt) => named(String(pt), "format.spacing", { pt })),
  "line",
  { label: "format.customSpacing", do: (doing) => doing.ask({
    title: "format.characterSpacing", fields: [{ name: "pt", label: "ask.points", kind: "number", value: "0", least: -100, most: 100 }], press: "ask.apply",
    then: ({ pt }) => doing.run("format.spacing", { pt: Number(pt) }),
  }) },
]);
/** Format › Text › Color and Highlight color, the toolbar's palettes. */
export const textColours: Line[] = [
  { label: "format.textColor", sub: [{ label: "format.textColor", colour: { theme: "slides", pick: (colour) => (doing) => doing.run("format.color", { color: colour }) } }] },
  { label: "format.highlightColor", sub: [{ label: "format.highlightColor", colour: { none: "colour.transparent", noneLast: true,
    pick: (colour) => (doing) => doing.run("format.highlight", colour ? { color: colour } : {}) } }] },
];
/** Line & paragraph spacing's space before and after a paragraph, a line's height of it as the original adds. */
export const paragraphSpace: Line[] = [
  runs("format.spaceBefore", "format.paragraph", { spaceBefore: 10 }),
  runs("format.spaceAfter", "format.paragraph", { spaceAfter: 10 }),
];

const listed = (here: Here) => Boolean(here.bullets || here.numbering);
/** Bullets & numbering › List options: the list's numbers or bullet, numbering from 1 again, another bullet; greyed outside a list. */
export const slideListOptions: Line = {
  label: "format.listOptions", off: (here) => !listed(here),
  sub: [
    { label: "format.listOptions", drawn: { columns: 5, tiles: ([["list.decimal", "arabicPeriod", "1"], ["list.upperLetterMark", "alphaUcPeriod", "A"],
      ["list.lowerLetterMark", "alphaLcPeriod", "a"], ["list.upperRomanMark", "romanUcPeriod", "I"], ["list.lowerRomanMark", "romanLcPeriod", "i"]] as const)
      .map(([label, scheme, glyph]) => ({ label, glyph, do: (doing: Doing) => doing.run("format.numbering", { on: true, scheme }) })) } },
    "line",
    { label: "format.listOptions", drawn: { columns: 5, tiles: ([["list.bulletDisc", "•"], ["list.bulletCircle", "○"], ["list.bulletSquare", "■"], ["list.bulletArrow", "➢"],
      ["list.bulletStar", "◆"]] as const).map(([label, char]) => ({ label, glyph: char, do: (doing: Doing) => doing.run("format.bullets", { on: true, char }) })) } },
    "line",
    { label: "list.restart", do: (doing) => doing.run("format.numbering", { on: true, start: 1 }), off: (here) => !here.numbering },
    { label: "list.moreBullets", do: (doing) => doing.ask({
      title: "list.moreBullets", fields: [{ name: "char", label: "ask.symbol", placeholder: "✓ – □ ◆" }], press: "ask.insert",
      then: ({ char }) => char.trim() && doing.run("format.bullets", { on: true, char: [...char.trim()][0] }),
    }) },
  ],
};
/** Borders & lines › Arrowhead size: the line's ends small, medium or large. */
export const arrowheadSizes: Line = under("format.arrowheadSize", (["sm", "med", "lg"] as const).map((size): Line => ({
  label: `arrowhead.${size}`, do: (doing) => doing.run("shape.line", { headSize: size, tailSize: size }),
})));

type Deck = { selection?: { slide?: number; slides?: number[] }; slides?: { id: number }[] };
/** Slide › Move slide: the slide shown, or those chosen down the side, to the beginning, up, down or to the end. */
const moved = (to: "start" | "up" | "down" | "end"): Do => async (doing) => {
  const { selection = {}, slides = [] } = ((await doing.run("document.inspect")) ?? {}) as Deck;
  // Those chosen are told by their names in the file, not by their places.
  const named = (selection.slides ?? []).map((id) => slides.findIndex((slide) => slide.id === id)).filter((at) => at >= 0);
  const chosen = named.length ? named.sort((one, other) => one - other) : [selection.slide ?? 0];
  const first = chosen[0], last = chosen[chosen.length - 1], others = slides.length - chosen.length;
  const at = { start: 0, up: Math.max(0, first - 1), down: Math.min(others, first + 1), end: others }[to];
  if (at === first && chosen.length === last - first + 1) return;
  // One at a time from the first, each to its place after those moved before it; then shown and chosen where they went.
  for (const [n, from] of chosen.entries()) await doing.run("slide.move", { from: from < at + n ? from - n : from, to: at + n });
  await doing.run("slide.go", { index: at });
  if (chosen.length > 1) await doing.run("slide.selectSlides", { indices: chosen.map((_, n) => at + n) });
};
/** Chosen in the list down the side, where the original's keys move them. */
const inList = (here: Here) => !here.picked && !here.nothing;
const atStart = (here: Here) => here.view.slideAt === 0;
const atEnd = (here: Here) => here.view.slideAt === here.view.slideCount;
export const slideMoves: Line = under("slides.move", [
  { label: "slides.moveStart", do: moved("start"), off: atStart, own: true, alsoKeys: "Mod+Shift+Up", ownWhen: inList, finishing: ["slide.go", "slide.selectSlides"] },
  { label: "slides.moveUp", do: moved("up"), off: atStart, finishing: ["slide.go", "slide.selectSlides"] },
  { label: "slides.moveDown", do: moved("down"), off: atEnd, finishing: ["slide.go", "slide.selectSlides"] },
  { label: "slides.moveEnd", do: moved("end"), off: atEnd, own: true, alsoKeys: "Mod+Shift+Down", ownWhen: inList, finishing: ["slide.go", "slide.selectSlides"] },
], { off: (here) => atStart(here) && atEnd(here) });

/** Tools › Spelling, as the original's: the engine's check, and the person's own dictionary. */
export const spelling: Line = under("tools.spellCheck", [
  runs("tools.check", "app.dialog", { id: "spelling" }, { keys: "Mod+Alt+X", own: true, alsoKeys: "F7" }),
  { label: "tools.personalDictionary", do: (doing) => doing.ask({
    title: "tools.personalDictionary", fields: [{ name: "word", label: "ask.word" }], press: "ask.add", then: ({ word }) => doing.run("review.addToDictionary", { word }),
  }) },
]);
/** Tools › Preferences: the engine's own window. */
export const preferences = runs("tools.preferences", "app.preferences");
