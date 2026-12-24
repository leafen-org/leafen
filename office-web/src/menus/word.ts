// Word files' menu bar and toolbar: lines run by WordCraft's commands.
import { equationBarShown, showEquationBar } from "./equationBar";
import { editLines, emojiLine, fileMenu, fontLines, helpMenuOf, zoomLines, findKeys, dashboardLine, voiceLine, accessChecks } from "./common";
import { named, runs, under, type Do, type Doing, type Here, type Line, type Menu, type Picture, type Tool, type ToolIcon } from "./types";
import { formatNumber, t, type MessageKey } from "../i18n";
import { checklistLines, checklistOf, listOptionsLine } from "./wordLists";
import { accessibilityLine } from "./accessibilitySettings";
import { headersAndFooters } from "./headerFooterWindow";
import { countBoth, liveCountOn, setLiveCount } from "./LiveWordCount";
import { keptLine } from "./viewKept";
import { twoPresses } from "./keys";
import { grammarShown, showGrammar } from "./grammar";
import { variablesLine, wordChipLines } from "./smartChips";
import { blocks, tableTemplateLines } from "./wordBlocks";
import { borderLines, choices, imageLines, tableLines } from "./wordObjects";
import { contentsLine, crossReferenceLine, numberFormat, pageNumbers } from "./wordPages";
import { languageLines } from "./languages";
import { chartFromSheet, linkedObjectsLine } from "./sheetChartLines";
import { epubOf, zippedPage } from "./bookFiles";
import { styleMenu, stylesTool } from "./wordStyles";
import { listed } from "../joined";

const is = (what: keyof Here) => (here: Here) => Boolean(here[what]);
const seen = (what: string) => (here: Here) => Boolean(here.view[what]);

const link: Do = (doing) => doing.link();
/** Puts a picture or a chart in, the caret after it: left chosen, as the engine leaves it, the next letter would take its place. */
const placed = (doing: Doing, command: string, params: object) => Promise.all([doing.run(command, params), doing.run("select.collapse", { end: true })]);
const put = (doing: Doing) => ({ base64, name }: Picture) => void placed(doing, "insert.picture", { data: base64, alt: name });
const image: Do = (doing) => doing.picture(put(doing));
const imageFromDrive: Do = (doing) => doing.drivePicture?.(put(doing));
const imageFromCamera: Do = (doing) => doing.cameraPicture?.(put(doing));
const imageFromUrl: Do = (doing) => doing.urlPicture?.(put(doing));
/** Editing or suggesting, out of the engine's own Read Mode first, which is left for the layout it was in. */
const taking = (mode: "editing" | "suggesting"): Do => async (doing) => {
  const now = (await doing.run("view.state")) as { readMode?: boolean; mode?: string } | undefined;
  if (now?.readMode) await doing.run(now.mode === "web" ? "view.webLayout" : "view.printLayout");
  await doing.run("review.trackChanges", { value: mode === "suggesting" });
  doing.page.mode?.set(mode);
};

/** The modes, each with what it does under its name, as the list and View › Mode say. */
const modes: Line[] = [
  { label: "mode.editing", note: "mode.editingNote", mark: "editing", do: taking("editing"), on: (here) => !here.view.trackChanges && !here.view.readMode },
  { label: "mode.suggesting", note: "mode.suggestingNote", mark: "suggesting", do: taking("suggesting"), on: (here) => Boolean(here.view.trackChanges) && !here.view.readMode },
  // Read on the page's own, the pages as they are (editorModes.tsx); the word processor's Read Mode is a column of the words.
  { label: "mode.reading", note: "mode.readingNote", mark: "viewing", do: ({ page }) => page.mode?.set("viewing"), on: seen("readMode") },
];
const aligns: Line[] = [
  runs("format.left", "para.alignLeft", undefined, { keys: "Mod+L", on: (here) => here.align === "left" }),
  runs("format.center", "para.alignCenter", undefined, { keys: "Mod+E", on: (here) => here.align === "center" }),
  runs("format.right", "para.alignRight", undefined, { keys: "Mod+R", on: (here) => here.align === "right" }),
  runs("format.justify", "para.justify", undefined, { keys: "Mod+J", on: (here) => here.align === "justify" }),
];
const spacings: Line[] = [
  runs("format.single", "para.lineSpacing", { value: 1 }),
  named("1.15", "para.lineSpacing", { value: 1.15 }),
  named("1.5", "para.lineSpacing", { value: 1.5 }),
  runs("format.double", "para.lineSpacing", { value: 2 }),
  "line",
  runs("format.spaceBefore", "para.addSpaceBefore"),
  runs("format.noSpaceAfter", "para.removeSpaceAfter"),
  "line",
  runs("format.customSpacing", "para.dialog"),
  "line",
  runs("format.keepNext", "para.keepNext"),
  runs("format.keepLines", "para.keepLines"),
  runs("format.widows", "para.widowControl"),
  runs("format.pageBreakBefore", "para.pageBreakBefore"),
];
// The list galleries: six looks of a bulleted list and six of a numbered one,
// each the marks of its first three levels, which the levels under them take
// again in turn; a look is made the list's own (list.define).
type Level = { format: string; text: string };
const turns = (three: Level[]) => Array.from({ length: 9 }, (_, n) => three[n % 3]);
const bullet = (mark: string): Level => ({ format: "bullet", text: mark });
const number = (format: string, end: string) => (n: number): Level => ({ format, text: `%${n + 1}${end}` });
const defines = (levels: Level[]): Do => (doing) => doing.run("list.define", { levels });
const bulletLooks: [MessageKey, string, string, string][] = [
  ["list.discCircleSquare", "●", "○", "■"], ["list.diamondArrowSquare", "❖", "➢", "■"], ["list.checkbox", "❏", "❏", "❏"],
  ["list.arrowDiamondDisc", "➔", "◆", "●"], ["list.starCircleSquare", "★", "○", "■"], ["list.arrowCircleSquare", "➢", "○", "■"],
];
const bullets: Line[] = [{ label: "tool.bulletsMenu", tiles: bulletLooks.map(([label, one, two, three]) =>
  ({ label, marks: [one, two, two, three, one] as [string, string, string, string, string], do: defines(turns([bullet(one), bullet(two), bullet(three)])) })) }];
/** The list of the toolbar's bullets: the looks, and under a rule its checklist menu. */
const bulletsListed: Line[] = [...bullets, "line", { label: "format.checklistMenu", mark: "checklist", sub: checklistLines }];
const numberLooks: [MessageKey, [string, string, string, string, string], (n: number) => Level][] = [
  ["list.decimalPeriod", ["1.", "a.", "b.", "i.", "2."], (n) => number(["decimal", "lowerLetter", "lowerRoman"][n % 3], ".")(n)],
  ["list.decimalParen", ["1)", "a)", "b)", "i)", "2)"], (n) => number(["decimal", "lowerLetter", "lowerRoman"][n % 3], ")")(n)],
  ["list.decimalNested", ["1.", "1.1.", "1.2.", "1.2.1.", "2."], (n) => ({ format: "decimal", text: `${Array.from({ length: n + 1 }, (_, at) => `%${at + 1}`).join(".")}.` })],
  ["list.upperLetter", ["A.", "a.", "b.", "i.", "B."], (n) => number(["upperLetter", "lowerLetter", "lowerRoman"][n % 3], ".")(n)],
  ["list.upperRoman", ["I.", "A.", "B.", "1.", "II."], (n) => number(["upperRoman", "upperLetter", "decimal"][n % 3], ".")(n)],
  ["list.zeroDecimal", ["01.", "a.", "b.", "i.", "02."], (n) => number(["decimalZero", "lowerLetter", "lowerRoman"][n % 3], ".")(n)],
];
const numbers: Line[] = [{ label: "tool.numbersMenu", tiles: numberLooks.map(([label, marks, level]) => ({ label, marks, do: defines(Array.from({ length: 9 }, (_, n) => level(n))) })) }];

// In this order: bars, columns, lines, pie; then a spreadsheet's chart.
const charts: Line[] = [...(["bar", "column", "line", "pie"] as const).map((type): Line => ({ label: `chart.${type}`, do: (doing) => placed(doing, "insert.chart", { type }) })), "line", chartFromSheet];
const shapes: Line[] = (["rectangle", "roundedRectangle", "ellipse", "triangle", "diamond", "line", "arrow", "star", "heart"] as const)
  .map((kind) => runs(`shape.${kind}`, "insert.shape", { kind }));
const symbol: Do = (doing) => doing.ask({
  title: "insert.symbol", fields: [{ name: "char", label: "ask.symbol", placeholder: "© ™ → ★ ½ €" }], press: "ask.insert", then: ({ char }) => doing.run("insert.symbol", { char }),
});
const columns: Line[] = [1, 2, 3].map((count) => named(String(count), "layout.columns", { count }));
/** Format › Paragraph styles › Borders and shading. */
const bordersShading: Do = (doing) => doing.ask({
  title: "format.bordersShading",
  fields: [
    { name: "kind", label: "ask.border", kind: "choice", value: "bottom", choices: choices([["bottom", "border.bottom"], ["top", "border.top"], ["outside", "border.outside"], ["all", "border.all"], ["none", "border.none"]]) },
    { name: "color", label: "ask.borderColor", optional: true, placeholder: "000000" },
    { name: "shading", label: "ask.shading", optional: true, placeholder: "FFF2CC" },
  ],
  press: "ask.apply",
  then: async ({ kind, color, shading }) => {
    await doing.run("para.borders", { kind, ...(color ? { color: color.replace(/^#/u, "") } : {}) });
    if (shading) await doing.run("para.shading", { color: shading.replace(/^#/u, ""), paragraph: true });
  },
});
/** Tools › Preferences: what the engine's AutoCorrect and spelling do as one types. */
const preferences: Do = async (doing) => {
  const now = (await doing.run("tools.autocorrect", {})) as Record<string, unknown> | undefined;
  const view = (await doing.run("view.state", {})) as Record<string, unknown> | undefined;
  if (!now) return;
  const checking = view?.proofing !== false;
  const box = (name: string, label: MessageKey, on: boolean) => ({ name, label, kind: "check" as const, value: String(on) });
  doing.ask({
    title: "tools.preferences", press: "ask.done",
    fields: [
      box("capSentences", "prefs.capitalize", now.capSentences !== false), box("smartQuotes", "prefs.smartQuotes", now.smartQuotes !== false),
      box("links", "prefs.links", now.links !== false), box("lists", "prefs.lists", now.bullets !== false),
      box("markdown", "prefs.markdown", now.boldItalic === true), box("spelling", "prefs.spelling", checking),
    ],
    then: async (chosen) => {
      const yes = (name: string) => chosen[name] === "true";
      await doing.run("tools.autocorrect", {
        capSentences: yes("capSentences"), smartQuotes: yes("smartQuotes"), links: yes("links"), bullets: yes("lists"), numbering: yes("lists"), boldItalic: yes("markdown"),
      });
      if (yes("spelling") !== checking) await doing.run("review.proofing");
    },
  });
};

/** Tools › Dictionary: the word at the caret and its synonyms, to read. */
const dictionary: Do = async (doing) => {
  const found = (await doing.run("review.thesaurus", {})) as { word?: string; synonyms?: string[] } | undefined;
  if (!found) return;
  doing.ask({
    title: "tools.dictionary", fields: [], press: "ask.done", then: () => undefined,
    told: found.word
      ? [["dictionary.word", found.word], ["dictionary.synonyms", found.synonyms?.length ? listed(found.synonyms) : t("dictionary.noSynonyms")]]
      : [["dictionary.noWord", ""]],
  });
};


/** The comments beside the page shown or not: the engine's markup turned to that, where it isn't. */
const markupShown = (shown: boolean): Do => async (doing) => {
  const { showMarkup } = ((await doing.run("view.state")) ?? {}) as { showMarkup?: boolean };
  if (showMarkup !== shown) await doing.run("review.markup");
};

/** A file made of the engine's web page of the document (bookFiles.ts), given the person named for it. */
const madeOfPage = (ending: string, make: (html: Uint8Array, stem: string) => Uint8Array): Do => async ({ made, give, stem }) => {
  const html = await made?.("leafen-page.html", "file.save", { copy: true });
  if (html && give) give(make(html, stem ?? "document"), ending);
};

export const wordMenus: Menu[] = [
  fileMenu({
    blank: "kind.document",
    formats: [
      { label: "format.docx", do: ({ page }) => page.download() },
      { label: "format.pdf", do: ({ asPdf }) => asPdf("keep") },
      runs("format.odt", "file.save", { path: "*.odt" }),
      runs("format.txt", "file.save", { path: "*.txt" }),
      runs("format.rtf", "file.save", { path: "*.rtf" }),
      // The web page zipped with its pictures beside it, and an EPUB publication, both of the engine's web page.
      { label: "format.htmlZip", do: madeOfPage("zip", zippedPage) },
      { label: "format.epub", do: madeOfPage("epub", epubOf) },
      runs("format.md", "file.save", { path: "*.md" }),
    ],
    setup: runs("menu.pageSetup", "layout.pageSetup"),
    language: under("file.language", languageLines("review.language", "lang")),
  }),
  { label: "menu.edit", lines: [...editLines("text.delete"), "line", { label: "menu.findReplace", do: (doing) => doing.findReplace(), keys: findKeys, own: true }] },
  {
    label: "menu.view",
    lines: [
      under("menu.mode", modes),
      // The comments beside the page hidden or shown (the engine's markup, ticked as it is), all of them in its side
      // pane, and the drive's beside the file's. Minimised comments the engine can't draw.
      under("menu.comments", [
        { label: "menu.hideComments", keys: "Mod+Alt+Shift+J", own: true, on: (here) => here.view.showMarkup === false, do: markupShown(false) },
        { label: "menu.expandComments", keys: "Mod+Alt+Shift+W Mod+Alt+Shift+E", own: true, on: (here) => here.view.showMarkup !== false, do: markupShown(true) },
        "line",
        runs("menu.showComments", "view.commentsPane", undefined, { keys: "Mod+Alt+Shift+A", own: true }),
        { label: "menu.driveComments", do: ({ page }) => page.comment() },
      ]),
      // No tick, the line saying what it will do — fold the sidebar shown, unfold it folded. The sidebar is the page's outline
      // (useEditorOutline.tsx), not the word processor's Navigation pane, which the menus' search still finds.
      { label: "menu.outline", textAt: (_, page) => t(page?.outline?.shown === false ? "menu.outlineExpand" : "menu.outline"), keys: twoPresses("A", "H"), own: true,
        do: ({ page }) => page.outline?.toggle?.() },
      "line",
      // Text width, for a document without pages: greyed, as the engine sets no width of its own to the page.
      under("view.textWidth", [], { off: () => true }),
      "line",
      // One toggle, the page laid out as printed or not (Word's web layout), and the zoom only on the toolbar. Each kept for the
      // person (viewKept.ts), the equation toolbar in its own way.
      keptLine("docx", "printLayout", { label: "view.printLayout", on: (here) => here.view.mode === "print", do: async (doing) => {
        const now = (await doing.run("view.state")) as { mode?: string } | undefined;
        await doing.run(now?.mode === "print" ? "view.webLayout" : "view.printLayout");
      } }),
      keptLine("docx", "ruler", runs("view.ruler", "view.ruler", undefined, { on: seen("ruler") })),
      { label: "view.equationBar", on: () => equationBarShown(), do: () => showEquationBar(!equationBarShown()) },
      keptLine("docx", "marks", runs("view.marks", "view.marks", undefined, { on: seen("marks"), keys: "Mod+Shift+P", own: true })),
      "line",
      { label: "view.fullScreen", do: ({ page }) => page.fullScreen() },
    ],
  },
  {
    label: "menu.insert",
    lines: [
      under("insert.image", [{ label: "insert.imageUpload", do: image }, "line", { label: "insert.imageDrive", do: imageFromDrive, off: (_, page) => !page },
        { label: "insert.imageCamera", do: imageFromCamera }, { label: "insert.imageUrl", do: imageFromUrl }]),
      { label: "insert.table", sub: [under("table.templates", tableTemplateLines), { label: "insert.table", grid: (rows, cols) => (doing) => doing.run("insert.table", { rows, cols }) }] },
      under("insert.blocks", blocks),
      under("insert.smartChips", wordChipLines),
      { label: "insert.esignFields", do: ({ page }) => page.sign?.(), off: (_, page) => !page.sign },
      { label: "insert.link", do: link, keys: "Mod+K" },
      under("insert.drawing", [...shapes, "line", runs("insert.textBox", "insert.textBox"), runs("insert.wordArt", "insert.wordArt")]),
      under("insert.chart", charts),
      under("insert.symbols", [emojiLine, { label: "insert.symbol", do: symbol }]),
      runs("insert.equation", "insert.equation"),
      "line",
      // A document's tabs, which an Office file hasn't: off.
      { label: "insert.tabs", keys: "Shift+F11", do: () => undefined, off: () => true },
      runs("insert.horizontalLine", "insert.horizontalLine"),
      under("insert.break", [
        runs("insert.pageBreak", "insert.pageBreak", undefined, { keys: "Mod+Enter" }),
        runs("insert.columnBreak", "layout.break", { kind: "column" }),
        runs("insert.sectionNext", "layout.break", { kind: "nextPage" }),
        runs("insert.sectionHere", "layout.break", { kind: "continuous" }),
      ]),
      {
        label: "insert.bookmark",
        do: (doing) => doing.ask({ title: "insert.bookmark", fields: [{ name: "name", label: "ask.name" }], press: "ask.insert", then: ({ name }) => doing.run("insert.bookmark", { name: name.replace(/\s+/gu, "_") }) }),
      },
      under("insert.pageParts", [
        contentsLine,
        // Each on its two presses.
        runs("insert.header", "insert.editHeader", undefined, { keys: twoPresses("O", "H"), own: true }),
        runs("insert.footer", "insert.editFooter", undefined, { keys: twoPresses("O", "F"), own: true }),
        {
          label: "insert.inlineCaption",
          do: (doing) => doing.ask({
            title: "insert.caption",
            fields: [
              { name: "label", label: "ask.captionOf", kind: "choice", value: t("caption.figure"), choices: [t("caption.figure"), t("caption.table"), t("caption.equation")].map((label) => ({ value: label, label })) },
              { name: "text", label: "ask.text", optional: true },
            ],
            press: "ask.insert",
            then: ({ label, text }) => doing.run("references.caption", { label, ...(text ? { text } : {}) }),
          }),
        },
        crossReferenceLine,
        { label: "insert.figures", do: (doing) => doing.run("references.tableOfFigures", { label: t("caption.figure") }) },
        {
          label: "insert.watermark",
          do: (doing) => doing.ask({ title: "insert.watermark", fields: [{ name: "text", label: "ask.watermark", optional: true }], press: "ask.apply", then: ({ text }) => doing.run("design.watermark", text ? { text, diagonal: true } : { remove: true }) }),
        },
        under("insert.pageNumbers", pageNumbers),
        // Footnotes alone; an endnote is found by the menus' search.
        runs("insert.footnote", "references.footnote", {}, { keys: "Mod+Alt+F" }),
      ]),
      "line",
      { label: "insert.comment", do: (doing) => comment(doing), keys: "Mod+Alt+M" },
    ],
  },
  {
    label: "menu.format",
    lines: [
      under("format.text", [
        runs("format.bold", "format.bold", undefined, { keys: "Mod+B", on: is("bold") }),
        runs("format.italic", "format.italic", undefined, { keys: "Mod+I", on: is("italic") }),
        runs("format.underline", "format.underline", undefined, { keys: "Mod+U", on: is("underline") }),
        runs("format.strike", "format.strikethrough", undefined, { keys: "Mod+Shift+X", on: is("strike") }),
        runs("format.smallCaps", "format.smallCaps", undefined, { keys: "Mod+Shift+K", on: is("smallCaps") }),
        runs("format.superscript", "format.superscript", undefined, { on: is("superscript") }),
        runs("format.subscript", "format.subscript", undefined, { on: is("subscript") }),
        "line",
        under("format.size", [runs("format.larger", "format.growFont", undefined, { keys: "Mod+Shift+." }), runs("format.smaller", "format.shrinkFont", undefined, { keys: "Mod+Shift+," })]),
        under("format.letters", [runs("format.lower", "format.changeCase", { mode: "lower" }), runs("format.upper", "format.changeCase", { mode: "upper" }), runs("format.titleCase", "format.changeCase", { mode: "title" })]),
      ]),
      under("format.paragraphStyles", [
        { label: "format.bordersShading", do: bordersShading },
        "line",
        ...styleMenu,
      ]),
      under("format.align", [...aligns, "line", runs("format.indent", "para.indent", undefined, { keys: "Mod+M" }), runs("format.outdent", "para.outdent", undefined, { keys: "Mod+Shift+M" }), runs("format.indentOptions", "para.dialog")]),
      under("format.spacing", spacings),
      under("format.columns", [...columns, "line", {
        label: "format.moreColumns",
        do: (doing) => doing.ask({
          title: "format.columns",
          fields: [{ name: "count", label: "ask.columns", kind: "number", value: "2", least: 1, most: 12 }, { name: "space", label: "ask.gap", kind: "number", value: "36", least: 0, most: 300 }],
          press: "ask.apply",
          then: ({ count, space }) => doing.run("layout.columns", { count: Number(count), space: Number(space) }),
        }),
      }], { off: (here) => Boolean(here.table) }),
      under("format.lists", [listOptionsLine, under("format.numbers", numbers), under("format.bullets", bullets), under("format.checklistMenu", checklistLines)]),
      "line",
      // A window of where they stand and which pages have their own (headerFooterWindow.ts).
      { label: "format.headersFooters", do: headersAndFooters, finishing: ["file.save"] },
      { label: "format.pageNumbers", do: numberFormat },
      // Page orientation: a window of which part and which way, as Word's sections let it be.
      { label: "format.orientation", do: (doing) => doing.ask({
        title: "format.orientation",
        fields: [
          { name: "part", label: "ask.applyTo", kind: "choice", value: "all", choices: choices([["all", "orient.whole"], ["after", "orient.after"]]) },
          { name: "way", label: "ask.orientation", kind: "choice", value: "portrait", choices: choices([["portrait", "orient.portrait"], ["landscape", "orient.landscape"]]) },
        ],
        press: "ask.ok",
        then: async ({ part, way }) => {
          if (part === "after") await doing.run("layout.break", { kind: "nextPage" });
          return doing.run("layout.orientation", { value: way });
        },
      }) },
      "line",
      under("format.table", tableLines, { off: (here) => !here.table }),
      // An image and a drawing's borders are for the engine's picture or other object, chosen.
      under("format.image", imageLines, { off: (here) => !here.picture }),
      under("format.borders", borderLines, { off: (here) => !here.object }),
      "line",
      runs("format.clear", "format.clear", undefined, { keys: "Mod+\\", own: true }),
    ],
  },
  {
    label: "menu.tools",
    lines: [
      under("tools.spelling", [
        // The line and its keys; the engine's own F7 does the same.
        runs("tools.checkAll", "review.spelling", undefined, { keys: "Mod+Alt+X", own: true }), runs("tools.underlines", "review.proofing", undefined, { on: seen("proofing") }),
        { label: "tools.grammar", on: () => grammarShown(), do: showGrammar },
        {
          label: "tools.personalDictionary",
          do: (doing) => doing.ask({ title: "tools.personalDictionary", fields: [{ name: "word", label: "ask.word" }], press: "ask.add", then: ({ word }) => doing.run("review.addToDictionary", { word }) }),
        },
      ]),
      {
        label: "tools.wordCount",
        keys: "Mod+Shift+C",
        own: true,
        do: async (doing) => {
          const counted = await countBoth({ execute: doing.run });
          if (!counted) return;
          const { all, chosen } = counted;
          // The window: the counts, whether they show while the document is written, Cancel and OK.
          doing.ask({
            title: "tools.wordCount", fields: [{ name: "live", label: "count.whileTyping", kind: "check", value: String(liveCountOn()) }], press: "ask.ok",
            then: ({ live }) => setLiveCount(live === "true"),
            told: ([["count.pages", "pages"], ["count.words", "words"], ["count.letters", "charactersWithSpaces"], ["count.lettersOnly", "characters"]] as const)
              .map(([label, name]) => [label, chosen ? t("count.ofAll", { some: chosen[name], all: all[name] }) : formatNumber(all[name])]),
          });
        },
      },
      // A box to go through them in (EditorReview.tsx), on its two presses.
      { label: "tools.suggestions", keys: twoPresses("O", "U"), own: true, do: (doing) => doing.chips?.window?.("review") },
      { label: "tools.compareLine", do: ({ page }) => page.compare?.(), off: (_, page) => !page.compare },
      { label: "tools.citations", do: ({ page }) => page.citations?.(), off: (_, page) => !page.citations },
      { label: "tools.esign", do: ({ page }) => page.sign?.(), off: (_, page) => !page.sign },
      variablesLine,
      runs("tools.lineNumbers", "layout.lineNumbers", { value: "continuous" }),
      linkedObjectsLine,
      { label: "tools.dictionary", keys: "Mod+Shift+Y", alsoKeys: "Shift+F7", own: true, do: dictionary },
      "line",
      voiceLine("tools.voice"),
      "line",
      { label: "tools.notifications", do: ({ page }) => page.notifications() },
      { label: "tools.preferences", do: preferences },
      accessibilityLine("docx"),
      accessChecks,
      "line",
      dashboardLine,
    ],
  },
  helpMenuOf("help.documents"),
];

export function comment(doing: Parameters<Do>[0]) {
  doing.ask({ title: "insert.comment", fields: [{ name: "text", label: "ask.comment", kind: "lines" }], press: "ask.add", then: ({ text }) => doing.run("review.newComment", { text }) });
}

// Fitted to the page's width, it says so in words, whatever the zoom it comes to.
const zoomTool: Tool = { shown: (here) => (here.view.fit ? t("view.fit") : typeof here.view.zoom === "number" ? `${Math.round(here.view.zoom * 100)}%` : "100%"),
  label: "view.zoom", width: 75, fits: true, fitted: true,
  // The list: Fit, a rule, then the sizes, the one in force lit.
  lines: [runs("view.fit", "view.pageWidth", undefined, { lit: (here) => Boolean(here.view.fit) }), "line",
    ...zoomLines("view.zoom", "value", [50, 75, 90, 100, 125, 150, 200], (here) => (typeof here.view.zoom === "number" ? Math.round(here.view.zoom * 100) : undefined))] };

export const wordTools: Tool[] = [
  { icon: "undo", label: "menu.undo", keys: "Mod+Z", do: (doing) => doing.run("edit.undo") },
  { icon: "redo", label: "menu.redo", keys: "Mod+Y", do: (doing) => doing.run("edit.redo") },
  { icon: "print", label: "menu.print", keys: "Mod+P", do: ({ asPdf }) => asPdf("print") },
  // The words and keys for it (the menu's line has them too); the engine's own F7 does the same.
  { icon: "spell", label: "tools.checkAll", keys: "Mod+Alt+X", do: (doing) => doing.run("review.spelling") },
  { icon: "paint", label: "tool.paint", do: (doing) => doing.run("edit.formatPainter") },
  zoomTool,
  "line",
  stylesTool,
  "line",
  { shown: (here) => here.font ?? "", label: "tool.font", width: 97, lines: fontLines((name) => named(name, "format.font", { name, eastAsia: name }, { on: (here) => here.font === name })) },
  "line",
  { number: (here) => here.size, label: "tool.size", set: (size) => (doing) => doing.run("format.size", { size }), less: (doing) => doing.run("format.shrinkFont"), more: (doing) => doing.run("format.growFont"),
    lessKeys: "Mod+Shift+,", moreKeys: "Mod+Shift+." },
  "line",
  { icon: "bold", label: "format.bold", keys: "Mod+B", do: (doing) => doing.run("format.bold"), on: is("bold") },
  { icon: "italic", label: "format.italic", keys: "Mod+I", do: (doing) => doing.run("format.italic"), on: is("italic") },
  { icon: "underline", label: "format.underline", keys: "Mod+U", do: (doing) => doing.run("format.underline"), on: is("underline") },
  { icon: "textColour", label: "tool.textColour", lines: [{ label: "tool.textColour", colour: { current: (here) => here.colours?.text, pick: (colour) => (doing) => doing.run("format.color", { color: colour ?? "auto" }) } }] },
  { icon: "highlight", label: "tool.highlight", lines: [{ label: "tool.highlight", colour: { none: "colour.none", current: (here) => here.colours?.fill, pick: (colour) => (doing) => doing.run("format.shading", { color: colour }) } }] },
  "line",
  { icon: "link", label: "tool.insertLink", keys: "Mod+K", do: link },
  { icon: "comment", label: "tool.addComment", keys: "Mod+Alt+M", do: comment },
  { icon: "image", label: "tool.insertImage", do: image },
  "line",
  { icon: "left", label: "format.align", lines: [{ label: "format.align", icons: (["left", "center", "right", "justify"] as const).map((icon, n) => ({
    icon, label: (["format.left", "format.center", "format.right", "format.justify"] as const)[n],
    do: (doing: Doing) => doing.run(["para.alignLeft", "para.alignCenter", "para.alignRight", "para.justify"][n]), on: (here: Here) => (here.align ?? "left") === icon,
  })) }] },
  { icon: "spacing", label: "format.spacing", lines: spacings },
  // The lists' buttons answer keys that no line of the menus has; the indents and Clear formatting say
  // the keys their menu lines answer.
  { icon: "checklist", label: "tool.checklist", keys: "Mod+Shift+9", own: true, do: checklistOf(true), listLabel: "format.checklistMenu", lines: checklistLines },
  { icon: "bullets", label: "tool.bulletsDo", keys: "Mod+Shift+8", own: true, do: (doing) => doing.run("para.bullets"), listLabel: "tool.bulletsMenu",
    lines: bulletsListed },
  { icon: "numbering", label: "tool.numbersDo", keys: "Mod+Shift+7", own: true, do: (doing) => doing.run("para.numbering"), listLabel: "tool.numbersMenu",
    lines: numbers },
  { icon: "outdent", label: "format.outdent", keys: "Mod+Shift+M", do: (doing) => doing.run("para.outdent") },
  { icon: "indent", label: "format.indent", keys: "Mod+M", do: (doing) => doing.run("para.indent") },
  { icon: "clear", label: "format.clear", keys: "Mod+\\", do: (doing) => doing.run("format.clear") },
];
/** Greyed, as what would change the document is while it is only read. */
const greyed = (tool: Tool): Tool => (typeof tool === "object" && "do" in tool ? { ...tool, off: () => true } : tool);
const toolOf = (icon: ToolIcon): Tool => wordTools.find((tool) => typeof tool === "object" && "icon" in tool && tool.icon === icon) ?? "line";
/**
 * The toolbar while Review suggested edits shows the document as if all were accepted or rejected (changesPreview.ts): to
 * read it, printed or zoomed, what would change it greyed, and no more.
 */
export const wordPreviewTools: Tool[] = [greyed(toolOf("undo")), greyed(toolOf("redo")), toolOf("print"), greyed(toolOf("spell")), greyed(toolOf("paint")), zoomTool,
  "line", greyed(toolOf("comment"))];
export const wordModes = modes;
