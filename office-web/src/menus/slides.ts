// PowerPoint files' menu bar and toolbar: Google Slides' lines, run by DeckCraft's commands.
import { t, type MessageKey } from "../i18n";
import { editLines, fileMenu, fontLines, helpMenuOf, zoomLines, findKeys, dashboardLine, voiceLine } from "./common";
import { languageLines } from "./languages";
import { chartFromSheet, linkedObjectsLine } from "./sheetChartLines";
import { copySelected, printPreview, slideJpeg, slidesText } from "./slideFiles";
import { stopZooming, zooming, zoomToolButton } from "./zoomTool";
import { newLayout } from "./slideFiles";
import { accessibilityLine } from "./accessibilitySettings";
import { deckModeLine } from "./deckModeLines";
import type { Built } from "./here";
import { arrowheadSizes, arrowLine, characterSpacing, paragraphSpace, preferences, shapeGalleries, slideListOptions, slideMoves, spelling, textColours } from "./slidesMore";
import { named, runs, under, type Do, type Doing, type Here, type Line, type Menu, type Picture, type Tool } from "./types";
import { keptLine } from "./viewKept";

const is = (what: keyof Here) => (here: Here) => Boolean(here[what]);
const none = (here: Here) => !here.picked;
/** The theme builder is open (View › Theme builder): the theme or one of its layouts is being edited. */
const building = (here: Here) => here.view.master === true;
/** In it, the theme itself is chosen, and none of its layouts. */
const themeChosen = (here: Here) => building(here) && (here.view.built as Built | undefined)?.layout === null;

const put = (doing: Doing) => ({ base64, name }: Picture) => doing.run("insert.picture", { data: base64, name });
const image: Do = (doing) => doing.picture(put(doing));
export const imageFromDrive: Do = (doing) => doing.drivePicture?.(put(doing));
const imageFromCamera: Do = (doing) => doing.cameraPicture?.(put(doing));
const imageFromUrl: Do = (doing) => doing.urlPicture?.(put(doing));
const link: Do = (doing) => doing.link();
/** Insert › Image, as the original's: upload, the drive, the camera and an address in one group. */
const imageWays: Line[] = [{ label: "insert.imageUpload", do: image }, { label: "insert.imageDrive", do: imageFromDrive },
  { label: "insert.imageCamera", do: imageFromCamera }, { label: "insert.imageUrl", do: imageFromUrl }];
export const comment: Do = (doing) =>
  doing.ask({ title: "insert.comment", fields: [{ name: "text", label: "ask.comment", kind: "lines" }], press: "ask.add", then: ({ text }) => doing.run("comment.add", { text }) });
const opens = (label: MessageKey, id: string, more = {}): Line => runs(label, "app.dialog", { id }, more);
const pane = (label: MessageKey, name: string, more = {}): Line => runs(label, "view.pane", { pane: name }, more);

/** Where a shape put in from a menu stands: the middle of a wide slide, in points. */
const middle = (width: number, height: number) => [480 - width / 2, 270 - height / 2, width, height];
const shape = (label: MessageKey, preset: string, width = 160, height = 100): Line => runs(label, "shape.insert", { preset, rect: middle(width, height) });
const lines: Line[] = [
  shape("shape.line", "line", 200, 0), arrowLine, shape("shape.elbow", "bentConnector3", 200, 100), shape("shape.curve", "curvedConnector3", 200, 100),
  // Drawn on the slide with the pointer, as the original's (SlideDrawing.tsx).
  { label: "shape.freeCurve", do: (doing) => doing.draw?.("curve") }, { label: "shape.polyline", do: (doing) => doing.draw?.("polyline") },
  { label: "shape.scribble", do: (doing) => doing.draw?.("scribble") },
];
/** PowerPoint's own layouts, which a presentation keeps by their English names, in the screen's words; others by their own. */
const layoutWords: Record<string, MessageKey> = {
  "Title Slide": "layout.titleSlide", "Title and Content": "layout.titleAndContent", "Section Header": "layout.sectionHeader",
  "Two Content": "layout.twoContent", Comparison: "layout.comparison", "Title Only": "layout.titleOnly", Blank: "layout.blank",
  "Content with Caption": "layout.contentWithCaption", "Picture with Caption": "layout.pictureWithCaption",
  "Title and Vertical Text": "layout.titleAndVerticalText", "Vertical Title and Text": "layout.verticalTitleAndText",
};
const layoutLine = (name: string, command: string): Line =>
  Object.hasOwn(layoutWords, name) ? runs(layoutWords[name], command, { layout: name }) : named(name, command, { layout: name });
/** The presentation's own layouts. */
export const layouts = (here: Here): Line[] => (here.layouts ?? []).map((name) => layoutLine(name, "slide.layout"));
const added = (here: Here): Line[] => (here.layouts ?? []).map((name) => layoutLine(name, "slide.new"));
export const transitions: Line[] = ([
  ["transition.none", "none"], ["transition.fade", "fade"], ["transition.push", "push"], ["transition.wipe", "wipe"], ["transition.split", "split"],
  ["transition.reveal", "reveal"], ["transition.cover", "cover"], ["transition.uncover", "uncover"], ["transition.flash", "flash"], ["transition.morph", "morph"],
] as [MessageKey, string][]).map(([label, kind]) => runs(label, "transition.set", { kind }));
export const themes: Line[] = [
  ...["DeckCraft", "Harbor", "Ember", "Meadow", "Nocturne", "Paper"].map((name) => named(name, "design.theme", { name })),
  "line",
  runs("slides.importTheme", "app.browseThemeDialog"),
];
/**
 * Insert › Placeholder, as the original's: a layout's title, its subtitle, its body text, or a picture's frame in one of
 * three shapes, each beside its outline — while a layout is edited.
 */
const pictureFrame = (label: MessageKey, mark: "rectangle" | "roundedRectangle" | "ellipse", preset?: string): Line => ({
  label,
  mark,
  finishing: ["shape.change"],
  do: async (doing) => {
    await doing.run("master.insertPlaceholder", { kind: "picture" });
    if (preset) await doing.run("shape.change", { preset });
  },
});
const pictureFrames: Line[] = [
  pictureFrame("shape.rectangle", "rectangle"), pictureFrame("shape.roundedRectangle", "roundedRectangle", "roundRect"), pictureFrame("shape.ellipse", "ellipse", "ellipse"),
];
const placeholders: Line[] = [
  runs("placeholder.title", "master.placeholders", { title: true }),
  runs("placeholder.subtitle", "master.insertPlaceholder", { kind: "subTitle" }),
  runs("placeholder.body", "master.insertPlaceholder", { kind: "text" }),
  "line",
  under("placeholder.picture", pictureFrames),
];
// The original's order: bars, columns, lines, pie; then a spreadsheet's chart.
const charts: Line[] = [...(["bar", "column", "line", "pie"] as const).map((type) => runs(`chart.${type}`, "insert.chart", { type })), "line", chartFromSheet];
const aligns: Line[] = [
  runs("format.left", "format.alignLeft", undefined, { on: (here) => here.align === "left" }),
  runs("format.center", "format.alignCenter", undefined, { on: (here) => here.align === "center" }),
  runs("format.right", "format.alignRight", undefined, { on: (here) => here.align === "right" }),
  runs("format.justify", "format.justify", undefined, { on: (here) => here.align === "justify" }),
  "line",
  runs("format.indent", "format.indent"),
  runs("format.outdent", "format.outdent"),
  "line",
  runs("format.anchorTop", "format.anchor", { anchor: "top" }),
  runs("format.anchorMiddle", "format.anchor", { anchor: "middle" }),
  runs("format.anchorBottom", "format.anchor", { anchor: "bottom" }),
];
const spacings: Line[] = [
  runs("format.single", "format.lineSpacing", { lines: 1 }), named("1.15", "format.lineSpacing", { lines: 1.15 }), named("1.5", "format.lineSpacing", { lines: 1.5 }), runs("format.double", "format.lineSpacing", { lines: 2 }),
  "line", ...paragraphSpace, "line", runs("format.customSpacing", "format.paragraphDialog"),
];
const bullets: Line[] = ["•", "○", "■", "◆", "➢", "✓"].map((char) => named(char, "format.bullets", { on: true, char }));
const numbers: Line[] = [["1. 2. 3.", "arabicPeriod"], ["1) 2) 3)", "arabicParenR"], ["A. B. C.", "alphaUcPeriod"], ["a. b. c.", "alphaLcPeriod"], ["I. II. III.", "romanUcPeriod"], ["i. ii. iii.", "romanLcPeriod"]]
  .map(([text, scheme]) => named(text, "format.numbering", { on: true, scheme }));
// As the original's: its weights named in px, kept in the file as as many points; its dashes, its border's lines and
// its corners and ends, each a line of its own.
const weights: Line[] = [1, 2, 3, 4, 8, 12, 16, 24].map((width) => named(`${width}px`, "shape.line", { width }));
const dashes: Line[] = (["solid", "dot", "dash", "dashDot", "lgDash", "lgDashDot"] as const).map((dash) => runs(`dash.${dash}`, "shape.line", { dash }));
const compounds: Line[] = (["single", "double", "triple", "thinThick", "thickThin"] as const).map((compound) => runs(`compound.${compound}`, "shape.line", { compound }));
const decorations: Line[] = [
  ...(["round", "miter", "bevel"] as const).map((join) => runs(`join.${join}`, "shape.line", { join })),
  "line",
  ...(["flat", "round", "square"] as const).map((cap) => runs(`cap.${cap}`, "shape.line", { cap })),
];
export const turns: Line[] = [
  runs("turn.right", "arrange.rotateRight"), runs("turn.left", "arrange.rotateLeft"), runs("turn.horizontal", "arrange.flipHorizontal"), runs("turn.vertical", "arrange.flipVertical"),
];
export const orders: Line[] = [
  runs("arrange.front", "arrange.bringToFront"), runs("arrange.forward", "arrange.bringForward"), runs("arrange.backward", "arrange.sendBackward"), runs("arrange.back", "arrange.sendToBack"),
];
export const centres: Line[] = [runs("arrange.across", "arrange.align", { edge: "center", to: "slide" }), runs("arrange.down", "arrange.align", { edge: "middle", to: "slide" })];
export const guides: Line[] = [
  runs("view.guides", "view.guides", undefined, { on: (here) => Boolean(here.view.guides) }),
  "line",
  // A guide added is shown, as the original's.
  { label: "view.verticalGuide", do: (doing) => doing.run("guide.add", { vertical: true }).then(() => doing.run("view.guides", { on: true })) },
  { label: "view.horizontalGuide", do: (doing) => doing.run("guide.add", { vertical: false }).then(() => doing.run("view.guides", { on: true })) },
  "line",
  // As the original's: each guide's place by number, in its own window (GuidesWindow.tsx).
  { label: "guides.edit", do: (doing) => doing.chips?.window?.("guides") },
  "line",
  { label: "view.clearGuides", do: async (doing) => {
    const guides = ((await doing.run("guide.list")) as unknown[] | undefined) ?? [];
    // The last first, so the others keep their places, and all in a frame.
    await Promise.all(guides.map((_, at) => doing.run("guide.delete", { index: guides.length - 1 - at })));
  } },
];
/** Edit › Duplicate: what is picked on the slide, or the slides chosen in the list down the side, which the engine has another command for. */
const duplicate: Line = {
  label: "menu.duplicate", keys: "Mod+D", own: true, off: (here) => Boolean(here.nothing) && !here.picked,
  do: (doing) => {
    const here = doing.here?.();
    if (here?.picked) return doing.run("edit.duplicate");
    return here?.nothing ? undefined : doing.run("slide.duplicate");
  },
};
/** Format › Table, in a table: rows and columns put in or taken out, the cell split, rows and columns made even. */
export const tableLines: Line[] = [
  runs("table.rowAbove", "table.insertRowAbove"), runs("table.rowBelow", "table.insertRowBelow"),
  runs("table.columnLeft", "table.insertColumnLeft"), runs("table.columnRight", "table.insertColumnRight"),
  "line",
  runs("table.deleteRow", "table.deleteRow"), runs("table.deleteColumn", "table.deleteColumn"),
  "line",
  runs("table.split", "table.split"), runs("table.evenRows", "table.distributeRows"), runs("table.evenColumns", "table.distributeColumns"),
];
const instead = (doing: Doing) => ({ base64, name }: Picture) => doing.run("picture.change", { data: base64, name });
/** Format › Image, on a picture picked: cropping, another picture in its place, the picture as it came, its alt text. */
export const imageLines: Line[] = [
  {
    label: "image.crop",
    do: (doing) => doing.ask({
      title: "image.crop",
      fields: (["Left", "Top", "Right", "Bottom"] as const).map((side) => ({ name: side.toLowerCase(), label: `ask.crop${side}` as MessageKey, kind: "number" as const, value: "0", least: 0, most: 95 })),
      press: "ask.apply",
      then: (sides) => doing.run("picture.crop", Object.fromEntries(Object.entries(sides).map(([side, percent]) => [side, Number(percent) / 100]))),
    }),
  },
  under("image.replace", [{ label: "insert.imageUpload", do: (doing) => doing.picture(instead(doing)) }, { label: "insert.imageDrive", do: (doing) => doing.drivePicture?.(instead(doing)) },
    { label: "insert.imageCamera", do: (doing) => doing.cameraPicture?.(instead(doing)) }, { label: "insert.imageUrl", do: (doing) => doing.urlPicture?.(instead(doing)) }]),
  runs("image.reset", "picture.reset"),
  {
    label: "image.altText", own: true, alsoKeys: "Mod+Alt+Y", ownWhen: is("picked"),
    do: (doing) => doing.ask({ title: "image.altText", fields: [{ name: "text", label: "ask.altText", kind: "lines" }], press: "ask.apply", then: ({ text }) => doing.run("shape.altText", { text }) }),
  },
];
const zoomSizes = zoomLines("view.zoom", "percent", [50, 75, 90, 100, 125, 150, 200]);
/** As the original's: the toolbar's list Fit and the sizes; View's the same with zooming in and out after. */
const zooms: Line[] = [runs("view.fit", "view.fit"), "line", ...zoomSizes];
const zoomMenu: Line[] = [runs("view.fit", "view.fit"), ...zoomSizes, "line",
  runs("view.zoomIn", "view.zoomIn", undefined, { keys: "Mod+=" }), runs("view.zoomOut", "view.zoomOut", undefined, { keys: "Mod+-" })];

/**
 * Insert's New slide, Ctrl+M as well: in the theme builder a new layout, and with the theme itself chosen there a new
 * theme, which the original greys.
 */
const newSlide: Line = {
  label: "slides.new", keys: "Ctrl+M", own: true,
  textAt: (here) => t(themeChosen(here) ? "builder.newTheme" : building(here) ? "builder.newLayout" : "slides.new"),
  off: themeChosen,
  do: (doing) => {
    const here = doing.here?.();
    if (!here || !building(here)) return doing.run("slide.new");
    return themeChosen(here) ? undefined : newLayout(doing);
  },
};

export const slideMenus: Menu[] = [
  fileMenu({
    blank: "kind.presentation",
    reuse: runs("slides.import", "app.reuseSlidesDialog"),
    copy: under("menu.makeCopy", [{ label: "copy.entire", do: ({ page }) => page.copy() }, { label: "copy.selectedSlides", do: copySelected, off: (_, page) => !page.copySlides }]),
    formats: [
      { label: "format.pptx", do: ({ page }) => page.download() },
      { label: "format.pdf", do: ({ asPdf }) => asPdf("keep") },
      { label: "format.txt", do: slidesText },
      { label: "format.jpg", do: slideJpeg },
      { label: "format.png", do: ({ keep }) => keep("file.render", { scale: 2 }, "png") },
      "line",
      runs("format.others", "app.exportDialog"),
    ],
    setup: opens("menu.pageSetup", "slideSize"),
    preview: { label: "preview.title", do: printPreview },
    // As the original's: every text of the presentation in the language chosen.
    language: under("file.language", languageLines("format.languageAll", "lang")),
  }),
  {
    label: "menu.edit",
    lines: [...editLines("edit.delete"), duplicate, "line", { label: "menu.findReplace", do: (doing) => doing.findReplace(), keys: findKeys, own: true }],
  },
  {
    label: "menu.view",
    lines: [
      deckModeLine("editing"),
      "line",
      // As the original's: the slideshow, motion and the sorter on its keys, guides and snapping each a list.
      { label: "editor.present", do: ({ page }) => page.present(), keys: "Mod+Enter", own: true },
      // The theme builder greys the motion, the speaker notes and the slides' list, as the original's.
      pane("slides.motion", "animation", { keys: "Mod+Alt+Shift+B", own: true, off: building }),
      // Pressed again while it is open, the theme builder closes, as the original's.
      { label: "slides.master", do: (doing) => doing.run(doing.here?.().view.master ? "view.closeMaster" : "view.slideMaster") },
      under("menu.comments", [pane("menu.showComments", "comments", { keys: "Mod+Alt+Shift+A", own: true }), { label: "menu.driveComments", do: ({ page }) => page.comment() }]),
      "line",
      { label: "slides.sorter", on: (here) => here.view.view === "sorter", keys: "Mod+Alt+1", own: true,
        do: (doing) => doing.run(doing.here?.().view.view === "sorter" ? "view.normal" : "view.sorter") },
      keptLine("pptx", "ruler", runs("view.ruler", "view.ruler", undefined, { on: (here) => Boolean(here.view.ruler) })),
      "line",
      under("view.guidesMenu", guides),
      under("view.snap", [
        { label: "view.snapGrid", on: (here) => Boolean(here.view.snap), do: (doing) => doing.run("view.gridOptions", { snap: !doing.here?.().view.snap }) },
        { label: "view.snapGuides", on: (here) => Boolean(here.view.smartGuides), do: (doing) => doing.run("view.gridOptions", { smartGuides: !doing.here?.().view.smartGuides }) },
      ]),
      "line",
      // The person's, kept (viewKept.ts).
      keptLine("pptx", "notes", runs("view.notes", "view.notes", undefined, { on: (here) => Boolean(here.view.notes), off: building })),
      keptLine("pptx", "thumbnails", runs("slides.showFilmstrip", "view.thumbnails", undefined, { on: (here) => here.view.thumbsHidden !== true, off: building })),
      "line",
      under("view.zoom", zoomMenu),
      { label: "view.fullScreen", do: ({ page }) => page.fullScreen() },
    ],
  },
  {
    label: "menu.insert",
    lines: [
      under("insert.image", imageWays),
      runs("insert.textBox", "insert.textBox", { rect: middle(300, 50) }),
      under("insert.shape", shapeGalleries),
      { label: "insert.table", sub: [{ label: "insert.table", grid: (rows, cols) => (doing) => doing.run("insert.table", { rows, cols }) }] },
      under("insert.chart", charts),
      under("insert.line", lines),
      runs("insert.wordArt", "insert.wordArt"),
      runs("insert.diagram", "insert.smartArt"),
      "line",
      { label: "insert.templates", do: ({ page }) => page.templates?.(), off: (_, page) => !page.templates },
      "line",
      runs("insert.video", "app.insertVideoDialog"),
      runs("insert.audio", "app.insertAudioDialog"),
      "line",
      opens("insert.symbol", "symbol", { off: none }),
      pane("insert.animation", "animation", { off: none }),
      "line",
      { label: "insert.link", do: link, keys: "Mod+K", off: none },
      { label: "insert.comment", do: comment, keys: "Mod+Alt+M", own: true },
      "line",
      newSlide,
      runs("insert.slideNumber", "insert.slideNumber"),
      under("insert.placeholder", placeholders, { off: (here) => !here.view.master }),
      opens("insert.headerFooter", "headerFooter"),
    ],
  },
  {
    label: "menu.format",
    lines: [
      under("format.text", [
        runs("format.bold", "format.bold", undefined, { keys: "Mod+B", on: is("bold") }),
        runs("format.italic", "format.italic", undefined, { keys: "Mod+I", on: is("italic") }),
        runs("format.underline", "format.underline", undefined, { keys: "Mod+U", on: is("underline") }),
        runs("format.strike", "format.strikethrough", undefined, { on: is("strike") }),
        runs("format.superscript", "format.superscript", undefined, { on: is("superscript") }),
        runs("format.subscript", "format.subscript", undefined, { on: is("subscript") }),
        "line",
        characterSpacing,
        under("format.size", [runs("format.larger", "format.grow"), runs("format.smaller", "format.shrink")]),
        ...textColours,
        under("format.letters", [runs("format.lower", "format.case", { mode: "lower" }), runs("format.upper", "format.case", { mode: "upper" }), runs("format.titleCase", "format.case", { mode: "title" })]),
        "line",
        runs("format.fontWindow", "format.fontDialog", undefined, { keys: "Mod+T" }),
      ], { off: none }),
      under("format.align", aligns, { off: none }),
      under("format.spacing", spacings, { off: none }),
      under("format.lists", [under("format.numbers", numbers), under("format.bullets", bullets), slideListOptions], { off: none }),
      "line",
      under("format.table", tableLines, { off: (here) => !here.table }),
      under("format.image", imageLines, { off: none }),
      under("format.borders", [
        { label: "tool.stroke", sub: [{ label: "tool.stroke", colour: { none: "colour.none", pick: (colour) => (doing) => doing.run("shape.line", colour ? { color: colour } : { none: true }) } }] },
        under("tool.weight", weights), under("tool.compound", compounds), under("tool.dash", dashes), under("tool.decoration", decorations), arrowheadSizes,
      ], { off: none }),
      "line",
      pane("format.options", "format", { off: none }),
      runs("format.clear", "format.clear", undefined, { off: none, keys: "Mod+\\", own: true }),
    ],
  },
  {
    // Greyed while the theme builder is open, as the original's.
    label: "menu.slide",
    off: building,
    lines: [
      runs("slides.new", "slide.new", undefined, { keys: "Ctrl+M", own: true }),
      "line",
      runs("slides.duplicate", "slide.duplicate"), runs("slides.delete", "slide.delete"), runs("slides.skip", "slide.hide"), slideMoves,
      "line",
      pane("slides.background", "background"),
      under("slides.layout", layouts),
      under("slides.transition", [...transitions, "line", runs("transition.all", "transition.applyAll")]),
      "line",
      runs("slides.editTheme", "view.slideMaster"),
      under("slides.theme", themes),
    ],
  },
  {
    label: "menu.arrange",
    lines: [
      under("arrange.order", orders, { off: none }),
      under("arrange.align", ([["format.left", "left"], ["format.center", "center"], ["format.right", "right"], "line", ["format.top", "top"], ["format.middle", "middle"], ["format.bottom", "bottom"]] as ([MessageKey, string] | "line")[])
        .map((one) => (one === "line" ? one : runs(one[0], "arrange.align", { edge: one[1], to: "selection" }))), { off: none }),
      under("arrange.distribute", [runs("arrange.across", "arrange.distribute", { dir: "horizontal" }), runs("arrange.down", "arrange.distribute", { dir: "vertical" })], { off: none }),
      under("arrange.centre", centres, { off: none }),
      under("format.rotate", turns, { off: none }),
      under("format.image", imageLines, { off: none }),
      "line",
      runs("arrange.group", "arrange.group", undefined, { off: none }),
      runs("arrange.ungroup", "arrange.ungroup", undefined, { off: none }),
    ],
  },
  { label: "menu.tools", lines: [spelling, linkedObjectsLine, runs("tools.dictionary", "review.thesaurusPane", undefined, { keys: "Shift+F7", own: true }),
    { label: "qa.history", do: (doing) => doing.chips?.panel("questions") }, "line",
    voiceLine("tools.voiceNotes"), { label: "tools.notifications", do: ({ page }) => page.notifications() }, preferences, "line", accessibilityLine("pptx"), runs("tools.accessibility", "app.dialog", { id: "accessibility" }), "line", dashboardLine] },
  helpMenuOf("help.presentations"),
];

// As the original's toolbar: its front is the same whatever is picked; then, with nothing picked, the
// comment and the slide's Background, Layout, Theme and Transition in words, and with a shape or text
// picked, what formats them. (Its Create slide asks Gemini, which Leafen leaves to outside agents.)
// While the theme builder is open, a new layout stands for a new slide, placeholders for the text box, and
// of the words only Background.
const straight = shape("shape.line", "line", 200, 0);
const newSlideTool: Tool = { icon: "add", label: "slides.new", do: (doing) => doing.run("slide.new"), listLabel: "slides.newLayout", lines: added };
// Its list of layouts greyed; with the theme itself chosen, a new theme, greyed, as the original's.
const newLayoutTool: Tool = {
  icon: "add", label: "builder.newLayout", keys: "Ctrl+M", do: (doing) => newLayout(doing), listLabel: "slides.newLayout", lines: [], listOff: () => true,
};
const newThemeTool: Tool = { icon: "add", label: "builder.newTheme", keys: "Ctrl+M", do: () => undefined, off: () => true, listLabel: "slides.newLayout", lines: [] };
const editing: Tool[] = [
  "line",
  { icon: "undo", label: "menu.undo", keys: "Mod+Z", do: (doing) => doing.run("edit.undo") },
  { icon: "redo", label: "menu.redo", keys: "Mod+Y", do: (doing) => doing.run("edit.redo") },
  { icon: "print", label: "menu.print", keys: "Mod+P", do: ({ asPdf }) => asPdf("print") },
  { icon: "paint", label: "tool.paint", do: (doing) => doing.run("format.painter"), off: none },
  // As the original's: a tool, the slide zoomed in where it is pressed while it is on (zoomTool.ts).
  zoomToolButton,
  // Fitted to the window, the original says so in words, whatever the zoom it comes to.
  { shown: (here) => (here.view.fit ? t("view.fit") : typeof here.view.zoom === "number" ? `${Math.round(here.view.zoom * 100)}%` : ""), label: "view.zoom", width: 79, lines: zooms },
  "line",
  // The page is picking but while the zoom tool is on, which picking turns off.
  { icon: "select", label: "tool.select", keys: "Esc", do: () => stopZooming(), on: () => !zooming() },
];
const textBoxTool: Tool = { icon: "textBox", label: "insert.textBox", do: (doing) => doing.run("insert.textBox", { rect: middle(300, 50) }) };
// The theme builder's, each a list as the original's: a text box or a title, subtitle or body placeholder; a picture,
// or a picture's placeholder of one of three shapes.
const placeholderTools: Tool[] = [
  { icon: "textBox", label: "builder.textPlaceholder", lines: [runs("insert.textBox", "insert.textBox", { rect: middle(300, 50) }), "line", ...placeholders.slice(0, 3)] },
  { icon: "image", label: "builder.imagePlaceholder", lines: [under("insert.image", imageWays, { mark: "image" }), under("placeholder.picture", pictureFrames)] },
];
const drawing: Tool[] = [
  { icon: "shape", label: "insert.shape", lines: shapeGalleries },
  { icon: "drawLine", label: "insert.line", do: (doing) => straight !== "line" && straight.do?.(doing), listLabel: "tool.lineKinds", lines },
  "line",
];
const comment_: Tool = { icon: "comment", label: "tool.addComment", keys: "Mod+Alt+M", do: comment };
const backgroundTool: Tool = { word: "slides.backgroundWord", label: "slides.background", width: 46, lines: [
  { label: "slides.background", colour: { none: "slides.backgroundReset", pick: (colour) => (doing) => doing.run("design.background", colour ? { color: colour } : { reset: true }) } },
] };
// The theme builder's Theme colours, its side sheet (ThemeColours.tsx).
const themeColoursTool: Tool = { word: "builder.themeColoursWord", label: "builder.themeColoursTip", width: 55, icon: "palette", do: (doing) => doing.chips?.panel("themeColours") };
const unpickedBuilding: Tool[] = [comment_, "line", backgroundTool, "line", themeColoursTool];
const unpicked: Tool[] = [
  comment_, "line", backgroundTool,
  "line",
  { word: "slides.layoutWord", label: "slides.layout", width: 60, lines: layouts },
  "line",
  { word: "slides.themeWord", label: "slides.theme", width: 46, lines: themes },
  "line",
  { word: "slides.transitionWord", label: "slides.transitionChange", width: 46, lines: [...transitions, "line", runs("transition.all", "transition.applyAll")] },
];
const picked: Tool[] = [
  { icon: "fill", label: "tool.fill", lines: [{ label: "tool.fill", colour: {
    none: "colour.transparent", noneLast: true, theme: "slides", gradient: (gradient) => (doing) => doing.run("shape.fill", { gradient }),
    pick: (colour) => (doing) => doing.run("shape.fill", colour ? { color: colour } : { none: true }) } }] },
  { icon: "stroke", label: "tool.stroke", lines: [{ label: "tool.stroke", colour: { none: "colour.transparent", noneLast: true, theme: "slides", pick: (colour) => (doing) => doing.run("shape.line", colour ? { color: colour } : { none: true }) } }] },
  { icon: "weight", label: "tool.weight", lines: weights },
  { icon: "dash", label: "tool.dash", lines: dashes },
  "line",
  { shown: (here) => here.font ?? "", label: "tool.font", width: 97, lines: fontLines((name) => named(name, "format.font", { family: name, eastAsia: name }, { on: (here) => here.font === name })) },
  "line",
  { number: (here) => here.size, label: "tool.size", set: (size) => (doing) => doing.run("format.size", { size }), less: (doing) => doing.run("format.shrink"), more: (doing) => doing.run("format.grow") },
  "line",
  { icon: "bold", label: "format.bold", keys: "Mod+B", do: (doing) => doing.run("format.bold"), on: is("bold") },
  { icon: "italic", label: "format.italic", keys: "Mod+I", do: (doing) => doing.run("format.italic"), on: is("italic") },
  { icon: "underline", label: "format.underline", keys: "Mod+U", do: (doing) => doing.run("format.underline"), on: is("underline") },
  { icon: "textColour", label: "tool.textColour", lines: [{ label: "tool.textColour", colour: { theme: "slides", pick: (colour) => (doing) => doing.run("format.color", { color: colour }) } }] },
  { icon: "highlight", label: "tool.highlight", lines: [{ label: "tool.highlight", colour: { none: "colour.none", pick: (colour) => (doing) => doing.run("format.highlight", colour ? { color: colour } : {}) } }] },
  "line",
  { icon: "link", label: "tool.insertLink", keys: "Mod+K", do: link },
  comment_,
  "line",
  { icon: "left", label: "format.align", lines: aligns },
  { icon: "spacing", label: "format.spacing", lines: spacings },
  { icon: "bullets", label: "format.bullets", lines: [...bullets, "line", runs("format.noList", "format.bullets", { on: false })] },
  { icon: "numbering", label: "format.numbers", lines: [...numbers, "line", runs("format.noList", "format.numbering", { on: false })] },
];
/** The toolbar where the person is. */
export const slideToolsAt = (here: Here): Tool[] => (building(here)
  ? [themeChosen(here) ? newThemeTool : newLayoutTool, ...editing, ...placeholderTools, ...drawing, ...(here.picked ? picked : unpickedBuilding)]
  : [newSlideTool, ...editing, textBoxTool, ...drawing, ...(here.picked ? picked : unpicked)]);
/** Every tool the toolbar has, whatever is picked and in the theme builder (src/menus/reach.ts walks them). */
export const slideTools: Tool[] = [newSlideTool, newLayoutTool, newThemeTool, ...editing, textBoxTool, ...placeholderTools, ...drawing, ...unpicked, themeColoursTool, ...picked];
