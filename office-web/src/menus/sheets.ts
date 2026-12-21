// Excel files' menu bar and toolbar: Google Sheets' lines, run by GridCraft's commands.
import { t, type MessageKey } from "../i18n";
import { editLines, emojiLine, fileMenu, fontLines, helpMenuOf, sizes, zoomLines, findKeys, dashboardLine } from "./common";
import { accessibilityLine } from "./accessibilitySettings";
import { extractLine, sheetChipLines, sheetChipLooks } from "./smartChips";
import { named, runs, under, type Do, type Here, type Line, type Menu, type Tool } from "./types";
import { customAngles, functionCategories, moveLines, optimization, randomize, settingsLine, sortRange, suggestionControls, trimWhitespace, wrapLines } from "./sheetsMore";
import { keepView, keptView } from "./viewKept";
import { importLine } from "./sheetImport";
import { columnLines, deleteColumnLine, deleteRowLine, filterLine, freezeLines, rowLines, sortSheetLines } from "./sheetPlaces";
import { showsLine } from "./sheetShows";
import { sheetPagesDo } from "./sheetPages";
import { sheetFormats } from "./sheetLocale";

const is = (what: keyof Here) => (here: Here) => Boolean(here[what]);
export const link: Do = (doing) => doing.link();
const picture = (placement: "cell" | "overCells"): Do => (doing) =>
  doing.picture(({ base64, mime, name }) => doing.run("insert.picture", { base64, mime, alt: name, placement }));
export const comment: Do = (doing) =>
  doing.ask({ title: "insert.comment", runs: "review.newComment", fields: [{ name: "text", label: "ask.comment", kind: "lines" }], press: "ask.add", then: ({ text }) => doing.run("review.newComment", { text }) });
export const note: Do = (doing) => doing.note();


/**
 * Excel's keys for a chart, a table and a comment, which the engine answers by itself: the page does, as it does the
 * lines for them, so that a protected sheet refuses them too (protectedSheet.ts). On a Mac it hears Control as Command.
 */
export const sheetKeys: { keys: string; do: Do }[] = [
  { keys: "Alt+F1", do: (doing) => doing.run("insert.chart") },
  ...["Mod+T", "Mod+L", "Ctrl+T", "Ctrl+L"].map((keys) => ({ keys, do: ((doing) => doing.run("insert.table")) as Do })),
  ...["Mod+Shift+F2", "Ctrl+Shift+F2"].map((keys) => ({ keys, do: comment })),
];

/** A rule for the cells picked: which of them, and in what colour. */
const rules: [MessageKey, object, boolean?][] = [
  ["rule.greater", { type: "cellIs", operator: "greater" }, true], ["rule.less", { type: "cellIs", operator: "less" }, true], ["rule.equal", { type: "cellIs", operator: "equal" }, true],
  ["rule.contains", { type: "containsText" }, true], ["rule.blank", { type: "blanks" }], ["rule.filled", { type: "noBlanks" }], ["rule.duplicate", { type: "duplicate" }],
];
export const conditional: Line[] = [
  ...rules.map(([label, rule, asks]): Line => ({
    label,
    do: (doing) => doing.ask({
      title: label, runs: "home.conditionalFormat",
      fields: [
        ...(asks ? [{ name: "value", label: "ask.value" as const }] : []),
        { name: "preset", label: "ask.colour", kind: "choice", value: "lightRedFillDarkRedText", choices: (["lightRedFillDarkRedText", "yellowFill", "greenFill", "redText"] as const).map((value) => ({ value, label: t(`preset.${value}`) })) },
      ],
      press: "ask.apply",
      then: ({ value, preset }) => doing.run("home.conditionalFormat", { rule: { ...rule, ...(value ? ("operator" in rule ? { value } : { text: value }) : {}), preset } }),
    }),
  })),
  "line",
  runs("rule.scale", "home.conditionalFormat", { rule: { type: "colorScale" } }),
  runs("rule.bars", "home.conditionalFormat", { rule: { type: "dataBar" } }),
  "line",
  runs("rule.clear", "home.clearRules"),
];
const protect: Do = (doing) =>
  doing.ask({ title: "data.protect", fields: [{ name: "password", label: "ask.password", optional: true }], press: "ask.apply", then: ({ password }) => doing.run("review.protectSheet", password ? { password } : {}) });
const splits = ([["split.comma", ","], ["split.semicolon", ";"], ["split.space", " "], ["split.tab", "\t"]] as [MessageKey, string][])
  .map(([label, delimiter]) => runs(label, "data.textToColumns", { delimiters: [delimiter] }));

const number = (label: MessageKey, format: string, hint: string): Line =>
  runs(label, "home.numberFormat", format.startsWith("=") ? { code: format.slice(1) } : { format }, { hint, on: (here) => here.style === (format.startsWith("=") ? format.slice(1) : format) });
// The lines' samples, and the accounting, currency, date and time formats, as the workbook's locale writes them (sheetLocale.ts), whatever language the screens speak.
const numbers = (): Line[] => {
  const { accounting, currency, currencyRounded, date, time, dateTime, samples } = sheetFormats();
  return [
    number("number.automatic", "General", ""),
    number("number.text", "Text", ""),
    "line",
    number("number.number", "=#,##0.00", samples.number),
    number("number.percent", "=0.00%", samples.percent),
    number("number.scientific", "=0.00E+00", samples.scientific),
    "line",
    number("number.accounting", `=${accounting}`, samples.accounting),
    number("number.financial", "=#,##0.00;(#,##0.00)", samples.financial),
    number("number.currency", `=${currency}`, samples.currency),
    number("number.currencyRounded", `=${currencyRounded}`, samples.currencyRounded),
    "line",
    number("number.date", `=${date}`, samples.date),
    number("number.time", `=${time}`, samples.time),
    number("number.dateTime", `=${dateTime}`, samples.dateTime),
    number("number.duration", "=[h]:mm:ss", "24:01:00"),
    "line",
    {
      label: "number.custom",
      do: (doing) => doing.ask({ title: "number.custom", fields: [{ name: "code", label: "ask.numberFormat", placeholder: "#,##0.0" }], press: "ask.apply", then: ({ code }) => doing.run("home.numberFormat", { code }) }),
    },
    runs("number.more", "home.formatCells", undefined, { keys: "Mod+1" }),
  ];
};
const aligns: Line[] = [
  runs("format.left", "home.alignLeft", undefined, { on: (here) => here.align === "Left" }),
  runs("format.center", "home.alignCenter", undefined, { on: (here) => here.align === "Center" }),
  runs("format.right", "home.alignRight", undefined, { on: (here) => here.align === "Right" }),
];
const valigns: Line[] = [
  runs("format.top", "home.alignTop", undefined, { on: (here) => here.valign === "Top" }),
  runs("format.middle", "home.alignMiddle", undefined, { on: (here) => here.valign === "Center" }),
  runs("format.bottom", "home.alignBottom", undefined, { on: (here) => here.valign === "Bottom" }),
];
const rotations: Line[] = [
  runs("rotate.none", "home.orientation", { angle: 0 }),
  runs("rotate.tiltUp", "home.orientation", { angle: "counterclockwise" }),
  runs("rotate.tiltDown", "home.orientation", { angle: "clockwise" }),
  runs("rotate.stacked", "home.orientation", { angle: "vertical" }),
  runs("rotate.up", "home.orientation", { angle: "up" }),
  runs("rotate.down", "home.orientation", { angle: "down" }),
  "line",
  customAngles,
];
const borders: Line[] = ([
  ["border.all", "all"], ["border.inside", "inside"], ["border.outside", "outside"], "line", ["border.top", "top"], ["border.bottom", "bottom"],
  ["border.left", "left"], ["border.right", "right"], "line", ["border.thick", "thickOutside"], ["border.none", "none"],
] as ([MessageKey, string] | "line")[]).map((one) => (one === "line" ? one : runs(one[0], "home.borders", { preset: one[1] })));
const merges: Line[] = [
  runs("merge.all", "home.mergeCells"), runs("merge.across", "home.mergeAcross"), runs("merge.center", "home.mergeCenter"), "line", runs("merge.undo", "home.unmergeCells"),
];
const sums: Line[] = [
  ...["SUM", "AVERAGE", "COUNT", "MAX", "MIN"].map((name) => named(name, "formulas.autoSum", { function: name })),
  "line",
  ...functionCategories,
  "line",
  // The original's Learn more: here the engine's window, which says what each function does.
  runs("fn.learnMore", "formulas.insertFunction"),
];
const pasted = (label: MessageKey, what: string, more: object = {}, line: Partial<Exclude<Line, "line">> = {}): Line =>
  runs(label, "edit.pasteSpecial", { what, ...more }, line);
export const pasteSpecial: Line = under("menu.pasteSpecial", [
  pasted("paste.values", "values", {}, { keys: "Mod+Shift+V", own: true }), pasted("paste.formats", "formats"), pasted("paste.formulas", "formulas"), pasted("paste.validation", "validation"),
  "line", pasted("paste.transposed", "all", { transpose: true }), "line", pasted("paste.widths", "columnWidths"), pasted("paste.noBorders", "allExceptBorders"),
]);
const charts: Line[] = (["column", "bar", "line", "pie", "area", "scatter"] as const).map((type) => runs(`chart.${type}`, "insert.chart", { type }));
const shapes: Line[] = (["rectangle", "roundedRectangle", "ellipse", "triangle", "line", "arrow"] as const).map((kind) => runs(`shape.${kind}`, "insert.shape", { kind }));
const zooms = zoomLines("view.zoom", "percent", [50, 75, 90, 100, 125, 150, 200]);

export const sheetMenus: Menu[] = [
  fileMenu({
    blank: "kind.spreadsheets",
    formats: [
      { label: "format.xlsx", do: ({ page }) => page.download() },
      // As the original's: the workbook as an OpenDocument spreadsheet, made of it here (ods/odsOf.ts).
      { label: "format.ods", do: ({ page }) => page.download("ods") },
      { label: "format.pdfSheet", do: ({ asPdf }) => asPdf("keep") },
      // As the original's: the web page a zip of every sheet's page (sheetPages.ts); the values the sheet shown's.
      { label: "format.html", do: sheetPagesDo },
      ...(["csv", "tsv"] as const).map((format): Line => ({ label: `format.${format}`, do: ({ keep }) => keep("file.saveBytes", { format }, format) })),
    ],
    setup: runs("menu.pageSetup", "pageLayout.pageSetup"),
    // New › Table, as the original's: a new spreadsheet with a table in it.
    more: [{ label: "insert.makeTable", do: ({ page }) => page.newFile("table") }],
    settings: settingsLine,
    // As the original's: after Open, a file's data brought in (sheetImport.ts).
    imports: importLine,
  }),
  {
    label: "menu.edit",
    lines: [
      // As the original's: no Paste without formatting here; its ⌘⇧V pastes the values alone.
      ...editLines("edit.clearContents").slice(0, 6),
      pasteSpecial,
      "line",
      runs("menu.selectAll", "edit.selectAll", undefined, { keys: "Mod+A" }),
      moveLines,
      under("menu.delete", [
        runs("delete.values", "edit.clearContents", undefined, { keys: "Delete" }),
        deleteRowLine, deleteColumnLine,
        runs("delete.shiftUp", "home.deleteCells", { shift: "up" }), runs("delete.shiftLeft", "home.deleteCells", { shift: "left" }),
        runs("delete.notes", "edit.clearComments"),
      ]),
      "line",
      { label: "menu.findReplace", do: (doing) => doing.findReplace(), keys: findKeys, own: true },
    ],
  },
  {
    label: "menu.view",
    lines: [
      under("view.show", [
        // The formula bar the person's, kept and ticked (viewKept.ts); the gridlines the sheet's own.
        { label: "view.formulaBar", on: () => keptView("xlsx").formulaBar ?? true, do: async (doing) => {
          const now = (await doing.run("view.formulaBar")) as { on?: boolean } | undefined;
          if (typeof now?.on === "boolean") keepView("xlsx", "formulaBar", now.on);
        } },
        showsLine("view.gridlines", "gridlines", "view.gridlines"), showsLine("view.formulas", "formulas", "formulas.showFormulas", { keys: "Ctrl+`", own: true }),
        showsLine("view.headings", "headings", "view.headings"),
      ]),
      under("view.freeze", freezeLines),
      under("view.group", [runs("group.make", "data.group"), runs("group.undo", "data.ungroup")]),
      under("menu.comments", [
        runs("menu.showComments", "review.showComments", undefined, { keys: "Mod+Alt+Shift+A", own: true }), runs("menu.showNotes", "review.showAllNotes"),
        { label: "menu.driveComments", do: ({ page }) => page.comment() },
      ]),
      "line",
      // As the original's: the sheets hidden, counted, each shown again from here.
      { label: "view.hiddenSheets", textAt: (here) => t("view.hiddenSheetsCount", { n: here.hiddenSheets?.length ?? 0 }), off: (here) => !here.hiddenSheets?.length,
        sub: (here) => (here.hiddenSheets ?? []).map(({ index, name }) => ({ label: "menu.item" as MessageKey, text: t("view.showSheet", { name }), do: (doing) => doing.run("sheet.unhide", { sheet: index }) })) },
      "line",
      // As the original's: as wide as its sizes.
      under("view.zoom", zooms, { fitted: true }),
      { label: "view.fullScreen", do: ({ page }) => page.fullScreen() },
    ],
  },
  {
    label: "menu.insert",
    lines: [
      under("insert.cells", [runs("insert.shiftRight", "home.insertCells", { shift: "right" }), runs("insert.shiftDown", "home.insertCells", { shift: "down" })]),
      under("insert.rows", rowLines),
      under("insert.columns", columnLines),
      runs("insert.sheet", "home.insertSheet", undefined, { keys: "Shift+F11" }),
      "line",
      runs("insert.makeTable", "insert.table"),
      { label: "insert.prebuilt", do: (doing) => doing.chips?.panel("prebuilt") },
      "line",
      under("insert.chart", charts),
      runs("insert.pivot", "insert.pivotTable"),
      under("insert.image", [{ label: "insert.imageInCell", do: picture("cell") }, { label: "insert.imageOver", do: picture("overCells") }]),
      under("insert.drawing", [...shapes, "line", runs("insert.textBox", "insert.textBox")]),
      "line",
      under("insert.function", sums),
      { label: "insert.link", do: link, keys: "Mod+K" },
      "line",
      runs("insert.checkbox", "insert.checkbox"),
      runs("insert.dropdown", "data.validation"),
      { label: "insert.emoji", sub: [emojiLine((char) => (doing) => doing.run("insert.symbol", { char }))] },
      under("insert.smartChips", sheetChipLines),
      "line",
      { label: "insert.comment", do: comment, keys: "Mod+Alt+M", own: true },
      { label: "insert.note", do: note, keys: "Shift+F2", own: true },
    ],
  },
  {
    label: "menu.format",
    lines: [
      under("format.theme", ["Craft", "Slate", "Meadow", "Ember", "Ocean", "Orchid", "Graphite"].map((name) => named(name, "pageLayout.theme", { name }))),
      "line",
      under("format.number", numbers),
      under("format.text", [
        runs("format.bold", "home.bold", undefined, { keys: "Mod+B", on: is("bold") }),
        runs("format.italic", "home.italic", undefined, { keys: "Mod+I", on: is("italic") }),
        runs("format.underline", "home.underline", undefined, { keys: "Mod+U", on: is("underline") }),
        runs("format.strike", "home.strikethrough", undefined, { on: is("strike") }),
      ]),
      under("format.alignment", [...aligns, "line", ...valigns]),
      wrapLines,
      under("format.rotate", rotations),
      sheetChipLooks,
      "line",
      under("tool.size", sizes.map((size) => named(String(size), "home.fontSize", { size }, { on: (here) => here.size === size }))),
      under("format.merge", merges),
      "line",
      runs("format.asTable", "home.formatAsTable", { style: "TableStyleMedium2" }),
      under("format.conditional", conditional),
      { label: "format.alternating", do: ({ page }) => page.alternating?.(), off: (_here, page) => !page.alternating },
      "line",
      runs("format.rowHeight", "home.autofitRowHeight"),
      runs("format.columnWidth", "home.autofitColumnWidth"),
      "line",
      runs("format.clear", "edit.clearFormats", undefined, { keys: "Mod+\\", own: true }),
    ],
  },
  {
    label: "menu.data",
    lines: [
      optimization,
      "line",
      under("data.sort", [...sortSheetLines, "line", runs("data.sortBy", "data.sort")]),
      sortRange,
      "line",
      filterLine,
      runs("insert.slicer", "insert.slicer"),
      "line",
      { label: "data.protect", do: protect },
      runs("data.unprotect", "review.unprotectSheet"),
      runs("data.names", "formulas.nameManager", undefined, { keys: "Mod+F3" }),
      runs("data.namedFunctions", "formulas.defineName"),
      randomize,
      "line",
      { label: "data.columnStats", do: (doing) => doing.chips?.panel("columnStats") },
      runs("data.validation", "data.validation"),
      under("data.cleanUp", [{ label: "data.cleanupSuggestions", do: (doing) => doing.chips?.panel("cleanup") }, runs("data.duplicates", "data.removeDuplicates"), trimWhitespace]),
      under("data.split", splits),
      extractLine,
    ],
  },
  {
    label: "menu.tools",
    lines: [
      suggestionControls,
      under("tools.calculation", [runs("tools.automatic", "formulas.calculationOptions", { mode: "automatic" }), runs("tools.manual", "formulas.calculationOptions", { mode: "manual" }), "line", runs("tools.calculateNow", "formulas.calculateNow", undefined, { keys: "F9" })]),
      runs("tools.formulaErrors", "formulas.errorChecking"),
      "line",
      // As the original's: the file's edit notification rules, and its comment notifications.
      under("tools.notifications", [{ label: "notices.editLine", do: ({ page }) => page.notifications("rules") }, { label: "notices.commentLine", do: ({ page }) => page.notifications() }]),
      accessibilityLine("xlsx"),
      runs("tools.accessibility", "review.checkAccessibility"),
      "line",
      dashboardLine,
    ],
  },
  helpMenuOf("help.spreadsheets", [runs("help.functions", "formulas.insertFunction")]),
];

export const sheetTools: Tool[] = [
  { icon: "undo", label: "menu.undo", keys: "Mod+Z", do: (doing) => doing.run("edit.undo") },
  { icon: "redo", label: "menu.redo", keys: "Mod+Y", do: (doing) => doing.run("edit.redo") },
  { icon: "print", label: "menu.print", keys: "Mod+P", do: ({ asPdf }) => asPdf("print") },
  { icon: "paint", label: "tool.paint", do: (doing) => doing.run("edit.formatPainter") },
  { shown: (here) => `${typeof here.view.zoom === "number" ? here.view.zoom : 100}%`, label: "view.zoom", width: 75, lines: zooms },
  "line",
  // As the original's button: the locale's currency, as Format › Number › Currency puts it in.
  { icon: "currency", label: "number.currency", do: (doing) => doing.run("home.numberFormat", { code: sheetFormats().currency }) },
  { icon: "percent", label: "number.percent", do: (doing) => doing.run("home.percent") },
  { icon: "fewer", label: "number.fewer", do: (doing) => doing.run("home.decreaseDecimal") },
  { icon: "further", label: "number.further", do: (doing) => doing.run("home.increaseDecimal") },
  { icon: "number", label: "format.number", lines: numbers },
  "line",
  { shown: (here) => here.font ?? "", label: "tool.font", width: 97, lines: fontLines((name) => named(name, "home.fontName", { name }, { on: (here) => here.font === name })) },
  "line",
  { number: (here) => here.size, label: "tool.size", set: (size) => (doing) => doing.run("home.fontSize", { size }), less: (doing) => doing.run("home.decreaseFontSize"), more: (doing) => doing.run("home.increaseFontSize") },
  "line",
  { icon: "bold", label: "format.bold", keys: "Mod+B", do: (doing) => doing.run("home.bold"), on: is("bold") },
  { icon: "italic", label: "format.italic", keys: "Mod+I", do: (doing) => doing.run("home.italic"), on: is("italic") },
  { icon: "strike", label: "format.strike", do: (doing) => doing.run("home.strikethrough"), on: is("strike") },
  { icon: "textColour", label: "tool.textColour", lines: [{ label: "tool.textColour", colour: {
    none: "colour.reset", current: (here) => here.colours?.text, theme: "sheets",
    pick: (colour) => (doing) => doing.run("home.fontColor", { color: colour ?? "auto" }) } }, "line", under("format.conditional", conditional)] },
  "line",
  { icon: "fill", label: "tool.fill", lines: [{ label: "tool.fill", colour: {
    none: "colour.reset", current: (here) => here.colours?.fill, theme: "sheets",
    pick: (colour) => (doing) => doing.run("home.fillColor", { color: colour ?? "none" }) } }, "line", under("format.conditional", conditional),
    { label: "format.alternating", do: ({ page }) => page.alternating?.(), off: (_here, page) => !page.alternating }] },
  { icon: "borders", label: "tool.borders", lines: borders },
  { icon: "merge", label: "format.merge", do: (doing) => doing.run("home.mergeCells"), listLabel: "tool.mergeType", lines: merges },
  "line",
  { icon: "left", label: "format.align", lines: aligns },
  { icon: "middle", label: "format.valign", lines: valigns },
  // As the original's list; its third, Clip, has no place in an Excel file.
  { icon: "wrap", label: "format.wrap", lines: (here) => [
    { label: "wrap.overflow", do: (doing) => (here.wrap ? doing.run("home.wrapText") : undefined), on: () => !here.wrap },
    { label: "wrap.wrap", do: (doing) => (here.wrap ? undefined : doing.run("home.wrapText")), on: () => Boolean(here.wrap) },
  ] },
  { icon: "rotate", label: "format.rotate", lines: rotations },
  "line",
  { icon: "link", label: "tool.insertLink", keys: "Mod+K", do: link },
  { icon: "comment", label: "tool.addComment", do: comment },
  { icon: "chart", label: "insert.chart", lines: charts },
  { icon: "filter", label: "data.filter", do: (doing) => doing.run("data.filter") },
  { icon: "sum", label: "insert.function", lines: sums },
];
