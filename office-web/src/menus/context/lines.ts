// The menu of the right button in each editor: the original's lines in the original's order, for where it was
// pressed (place.ts), by the engines' commands. Left out are the lines for what Leafen hasn't: Google's
// assistant, dictionary, Keep, smart chips and prebuilt tables, and a link to a cell or a heading.
import { copyText } from "@leafen/shared-web/copyText";
import { t, type MessageKey } from "../../i18n";
import { editLines } from "../common";
import { filterLine } from "../sheetPlaces";
import * as sheets from "../sheets";
import * as slides from "../slides";
import { runs, under, type Do, type Line } from "../types";
import { comment as wordComment } from "../word";
import { outlineChanged } from "../useEditorOutline";
import { slideMoves } from "../slidesMore";
import { borderLines, imageLines, pinLine as pin, propertiesLine as properties, sortDown, sortUp, splitLine as split } from "../wordObjects";
import { lettersOf, pressTwice, type Linked, type Place } from "./place";

const [, , , paste, pastePlain] = editLines("").slice(2, 7);
/** Cut and Copy, and what each kind deletes with, off where nothing is chosen. */
const takes = (chosen: boolean): [Line, Line] => [
  { label: "menu.cut", do: ({ copied }) => copied(true), keys: "Mod+X", off: () => !chosen },
  { label: "menu.copy", do: ({ copied }) => copied(false), keys: "Mod+C", off: () => !chosen },
];
const deletes = (command: string, chosen = true): Line => runs("menu.delete", command, undefined, { off: () => !chosen });
/** A line that says how many, or which, it acts on. */
const said = (label: MessageKey, values: Record<string, string | number>, act: Do, more: object = {}): Line => ({ label, textAt: () => t(label, values), do: act, ...more });
/** "Insert 1 row above" or "Insert 5 rows above". */
const counted = (one: MessageKey, many: MessageKey, n: number, act: Do): Line => (n > 1 ? said(many, { n }, act) : { label: one, do: act });
/** Lines with a rule between their groups, and none where a group is empty. */
const grouped = (...groups: (Line | false | null)[][]): Line[] =>
  groups.map((group) => group.filter((line): line is Line => Boolean(line))).filter((group) => group.length)
    .flatMap((group, n) => (n ? ["line" as const, ...group] : group));
const openAddress = (address: string) => /^(https?|mailto):/iu.test(address) && window.open(address, "_blank", "noopener");

/** The height or width of the rows or columns chosen, or as their contents need, as the original's Resize window. */
const resize = (label: MessageKey, values: Record<string, string | number>, of: "rows" | "columns", range: string): Line => {
  const [command, fit, param, size] = of === "rows" ? ["home.rowHeight", "home.autofitRowHeight", "height", "20"] : ["home.columnWidth", "home.autofitColumnWidth", "width", "64"];
  return said(label, values, (doing) => doing.ask({
    title: of === "rows" ? "context.resizeRow" : "context.resizeColumn",
    fields: [
      { name: "size", label: of === "rows" ? "context.rowPixels" : "context.columnPixels", kind: "number", value: size, least: 1, most: 2000 },
      { name: "fit", label: "context.fitData", kind: "check", value: "false" },
    ],
    press: "ask.ok",
    then: (asked) => (asked.fit === "true" ? doing.run(fit) : doing.run(command, { [of === "rows" ? "rows" : "cols"]: range, [param]: Number(asked.size) })),
  }));
};
const defineName: Line = { label: "context.defineName", do: (doing) => doing.ask({
  title: "context.defineName", fields: [{ name: "name", label: "ask.name" }], press: "ask.ok", then: ({ name }) => doing.run("formulas.defineName", { name: name.trim().replace(/\s+/gu, "_") }) }) };
const makeFilter = filterLine;
const validation = runs("data.validation", "data.validation");
const conditional = under("format.conditional", sheets.conditional);

function ofCells(place: Extract<Place, { in: "cells" }>): Line[] {
  const { rows, columns, whole, linked } = place;
  const [rowCount, columnCount] = [rows[1] - rows[0] + 1, columns[1] - columns[0] + 1];
  const [rowSpan, columnSpan] = [{ from: rows[0], to: rows[1] }, { from: lettersOf(columns[0]), to: lettersOf(columns[1]) }];
  const [theRows, theColumns] = [`${rows[0]}:${rows[1]}`, `${columnSpan.from}:${columnSpan.to}`];
  /** Acts on the rows, or on the columns, chosen: named where there are more than one. */
  const on = (n: number, one: MessageKey, many: MessageKey, span: { from: string | number; to: string | number }, act: Do) => (n > 1 ? said(many, span, act) : { label: one, do: act });
  const run = (command: string, params?: object): Do => (doing) => doing.run(command, params);
  const clipboard: Line[] = [...takes(true), paste, sheets.pasteSpecial];
  if (whole === "rows" || whole === "sheet") {
    return grouped(clipboard, [
      counted("context.rowAbove", "context.rowsAbove", rowCount, run("home.insertRows", { rows: theRows })),
      counted("context.rowBelow", "context.rowsBelow", rowCount, run("home.insertRows", { rows: `${rows[1] + 1}:${rows[1] + rowCount}` })),
      on(rowCount, "table.deleteRow", "context.deleteRows", rowSpan, run("home.deleteRows", { rows: theRows })),
      on(rowCount, "context.clearRow", "context.clearRows", rowSpan, run("edit.clearContents")),
      on(rowCount, "context.hideRow", "context.hideRows", rowSpan, run("home.hideRows", { rows: theRows })),
      rowCount > 1 && runs("context.unhideRows", "home.unhideRows", { rows: theRows }),
      resize(rowCount > 1 ? "context.resizeRows" : "context.resizeRow", rowSpan, "rows", theRows),
    ], [makeFilter], [conditional, validation], [under("context.moreRows", grouped(
      [said("context.freezeRows", { n: rows[1] }, run("view.freezePanes", { cell: `A${rows[1] + 1}` }))], [runs("context.groupRows", "data.group", { by: "rows" }), runs("group.undo", "data.ungroup")], [defineName]))]);
  }
  if (whole === "columns") {
    return grouped(clipboard, [
      counted("context.columnLeft", "context.columnsLeft", columnCount, run("home.insertColumns", { cols: theColumns })),
      counted("context.columnRight", "context.columnsRight", columnCount, run("home.insertColumns", { cols: `${lettersOf(columns[1] + 1)}:${lettersOf(columns[1] + columnCount)}` })),
      on(columnCount, "table.deleteColumn", "context.deleteColumns", columnSpan, run("home.deleteColumns", { cols: theColumns })),
      on(columnCount, "context.clearColumn", "context.clearColumns", columnSpan, run("edit.clearContents")),
      on(columnCount, "context.hideColumn", "context.hideColumns", columnSpan, run("home.hideColumns", { cols: theColumns })),
      columnCount > 1 && runs("context.unhideColumns", "home.unhideColumns", { cols: theColumns }),
      resize(columnCount > 1 ? "context.resizeColumns" : "context.resizeColumn", columnSpan, "columns", theColumns),
    ], [makeFilter], [runs("context.sortUp", "data.sortAscending"), runs("context.sortDown", "data.sortDescending")],
    [conditional, validation, runs("insert.dropdown", "data.validation")], [under("context.moreColumns", grouped(
      [said("context.freezeColumns", { n: columnSpan.to }, run("view.freezePanes", { cell: `${lettersOf(columns[1] + 1)}1` }))], [runs("context.groupColumns", "data.group", { by: "cols" }), runs("group.undo", "data.ungroup")], [defineName]))]);
  }
  return grouped(clipboard, [
    counted("context.rowAbove", "context.rowsAbove", rowCount, run("home.insertRows")),
    counted("context.columnLeft", "context.columnsLeft", columnCount, run("home.insertColumns")),
    under("context.insertCells", [runs("insert.shiftRight", "home.insertCells", { shift: "right" }), runs("insert.shiftDown", "home.insertCells", { shift: "down" })]),
  ], [
    on(rowCount, "table.deleteRow", "context.deleteRows", rowSpan, run("home.deleteRows")),
    on(columnCount, "table.deleteColumn", "context.deleteColumns", columnSpan, run("home.deleteColumns")),
    under("context.deleteCells", [runs("delete.shiftLeft", "home.deleteCells", { shift: "left" }), runs("delete.shiftUp", "home.deleteCells", { shift: "up" })]),
  ], [runs("context.makeTable", "insert.table"), makeFilter], [
    ...(linked ? linkLines(linked, "edit.clearHyperlinks", (doing) => (openAddress(linked.address) ? undefined : doing.run("link.open"))) : [{ label: "tool.insertLink" as const, do: sheets.link, keys: "Mod+K" }]),
    { label: "insert.comment", do: sheets.comment, keys: "Mod+Alt+M" }, { label: "context.note", do: sheets.note, keys: "Shift+F2" }, runs("insert.dropdown", "data.validation"),
  ], [under("context.moreCells", [conditional, validation, "line", defineName])]);
}

/** A link's own lines, in place of Insert link: changed and taken away on all of its words. */
function linkLines({ address, words }: Linked, remove: string, open: Do): Line[] {
  const on = (act: Do): Do => async (doing) => {
    if (words) await doing.run("select.range", words);
    return act(doing);
  };
  return [
    { label: "context.linkEdit", do: on((doing) => doing.link()), keys: "Mod+K" },
    { label: "context.linkOpen", do: open },
    { label: "context.linkCopy", do: () => copyText(address) },
    { label: "context.linkRemove", do: on((doing) => doing.run(remove)) },
  ];
}

function ofTab({ sheet, shown, at }: Extract<Place, { in: "tab" }>): Line[] {
  const alone = () => shown.length < 2;
  const place = shown.indexOf(sheet);
  return [
    runs("menu.delete", "home.deleteSheet", { sheet }, { off: alone }),
    runs("context.tabCopy", "sheet.move", { sheet, to: sheet + 1, copy: true }),
    // The spreadsheet names a sheet where its tab stands, on a double press, as the original does.
    { label: "menu.rename", do: () => pressTwice(at) },
    { label: "context.tabColour", sub: [{ label: "context.tabColour", colour: { none: "colour.reset", pick: (colour) => (doing) => doing.run("sheet.tabColor", { sheet, color: colour ? `#${colour}` : "none" }) } }] },
    runs("context.tabHide", "sheet.hide", { sheet }, { off: alone }),
    "line",
    runs("context.tabRight", "sheet.move", { sheet, to: shown[place + 1] }, { off: () => place >= shown.length - 1 }),
    runs("context.tabLeft", "sheet.move", { sheet, to: shown[place - 1] }, { off: () => place < 1 }),
  ];
}

const sheetObject = grouped([...takes(true), paste, deletes("object.delete")], [runs("arrange.forward", "arrange.bringForward"), runs("arrange.backward", "arrange.sendBackward")]);

const suggest = runs("context.suggest", "review.trackChanges", { value: true });
const similar = runs("context.similar", "select.similar");
const clear = runs("format.clear", "format.clear", undefined, { keys: "Mod+\\" });
const wordComments: Line = { label: "insert.comment", do: wordComment, keys: "Mod+Alt+M" };
const insertLink: Line = { label: "tool.insertLink", do: (doing) => doing.link(), keys: "Mod+K" };

/** Puts a heading taken out of the document's outline back in it: its style's level is its own again. */
const addToOutline: Line = { label: "outline.add", do: async (doing) => (await doing.run("para.outlineLevel", { level: null }), outlineChanged()) };

function ofWords({ chosen, link, suggestions, table, unlisted }: Extract<Place, { in: "words" }>): Line[] {
  const clipboard = [...takes(chosen), paste, pastePlain, deletes("text.delete", chosen)];
  // A word spelled wrong offers what it may be, first, as the original's.
  const spelling: Line[] = suggestions.length ? [
    ...suggestions.map((text): Line => ({ label: "menu.item", text, do: (doing) => doing.run("review.applySuggestion", { text }) })),
    runs("context.dictionary", "review.addToDictionary"), runs("context.ignore", "review.ignoreAll"),
  ] : [];
  if (table) {
    const { rows, columns } = table;
    const cells = rows > 1 || columns > 1;
    return grouped(spelling, clipboard, [
      counted("context.rowAbove", "context.rowsAbove", rows, (doing) => doing.run("table.insertRowAbove")),
      counted("context.rowBelow", "context.rowsBelow", rows, (doing) => doing.run("table.insertRowBelow")),
      counted("context.columnLeft", "context.columnsLeft", columns, (doing) => doing.run("table.insertColumnLeft")),
      counted("context.columnRight", "context.columnsRight", columns, (doing) => doing.run("table.insertColumnRight")),
    ], [
      counted("table.deleteRow", "context.removeRows", rows, (doing) => doing.run("table.deleteRow")),
      counted("table.deleteColumn", "context.removeColumns", columns, (doing) => doing.run("table.deleteColumn")),
      runs("table.delete", "table.deleteTable"),
    ], [pin, cells ? runs("table.merge", "table.merge") : split, under("context.sortTable", [sortUp, sortDown]),
      runs("table.evenRows", "table.distributeRows"), runs("table.evenColumns", "table.distributeColumns"), properties],
    [!chosen && (link ? null : insertLink)], link ? linkLines(link, "insert.removeLink", () => void openAddress(link.address)) : [],
    [under("context.more", [wordComments, suggest, similar, clear])]);
  }
  return grouped(spelling, clipboard, [wordComments, suggest],
    link ? linkLines(link, "insert.removeLink", () => void openAddress(link.address)) : [insertLink],
    [unlisted && addToOutline], [under("format.options", [similar]), clear]);
}

const wordObject = (picture: boolean) => grouped([...takes(true), paste, deletes("text.delete")], [wordComments],
  picture ? imageLines : imageLines.filter((line) => line !== "line" && line.label === "image.altText"), [under("format.borders", borderLines)]);

const slideComment: Line = { label: "insert.comment", do: slides.comment, keys: "Mod+Alt+M" };
const lineOf = (lines: Line[], label: MessageKey, more: object = {}): Line => ({ ...(lines.find((one) => one !== "line" && one.label === label) as object), ...more }) as Line;
const ofSlide: Line[] = [runs("slides.background", "view.pane", { pane: "background" }), under("slides.layout", slides.layouts), under("slides.theme", slides.themes)];
const moves = (slideMoves as { sub: Line[] }).sub;
const transition = under("slides.transition", slides.transitions);
const altText = lineOf(slides.imageLines, "image.altText", { keys: "Mod+Alt+Y" });
const slideLink: Line = { label: "insert.link", do: (doing) => doing.link(), keys: "Mod+K" };
const aligned = (label: MessageKey, edges: [MessageKey, string][]): Line => under(label, edges.map(([name, edge]) => runs(name, "arrange.align", { edge, to: "selection" })));
const alignments = [
  aligned("context.alignAcross", [["format.left", "left"], ["format.center", "center"], ["format.right", "right"]]),
  aligned("context.alignDown", [["format.top", "top"], ["format.middle", "middle"], ["format.bottom", "bottom"]]),
];
/** A picture's own, after what every object has. */
const ofPicture: Line[] = [...["image.crop", "image.replace", "image.reset"].map((label) => lineOf(slides.imageLines, label as MessageKey)), runs("image.removeBackground", "picture.removeBackground")];
const inTable = (...labels: MessageKey[]) => labels.map((label) => lineOf(slides.tableLines, label));
/** The table the caret is in, taken off the slide. */
const deleteTable: Line = { label: "table.delete", do: async (doing) => {
  const { selection } = ((await doing.run("document.inspect")) ?? {}) as { selection?: { shapes?: number[] } };
  await doing.run("text.exit");
  return selection?.shapes?.length ? doing.run("edit.delete", { ids: selection.shapes }) : undefined;
} };

function ofStrip({ slide, hidden }: Extract<Place, { in: "strip" }>): Line[] {
  return grouped([...takes(true), paste, pastePlain, deletes("slide.delete")], [
    runs("slides.new", "slide.new", undefined, { keys: "Ctrl+M" }), runs("slides.duplicate", "slide.duplicate"),
    runs(hidden ? "context.unskip" : "slides.skip", "slide.hide", { index: slide, hidden: !hidden }),
  ], ofSlide, [transition], [lineOf(moves, "slides.moveStart", { keys: "Mod+Shift+Up" }), lineOf(moves, "slides.moveEnd", { keys: "Mod+Shift+Down" })], [slideComment]);
}

function ofShape({ writing, chosen, several, group, what, link }: Extract<Place, { in: "shape" }>): Line[] {
  const look: Line[] = [under("arrange.order", slides.orders), under("format.rotate", slides.turns), under("arrange.centre", slides.centres)];
  const held = !writing || chosen;
  const clipboard = [...takes(held), paste, pastePlain, deletes("edit.delete", held)];
  const options = [runs("format.options", "view.pane", { pane: "format" })];
  if (what === "table" && writing) {
    return grouped(clipboard, inTable("table.rowAbove", "table.rowBelow", "table.columnLeft", "table.columnRight"),
      [...inTable("table.deleteRow", "table.deleteColumn"), deleteTable], inTable("table.evenRows", "table.evenColumns"), options);
  }
  // A picture or a chart has no words of its own to write or to link.
  const worded = !several && what !== "picture" && what !== "chart";
  return grouped(clipboard, [worded && !writing && runs("context.textEdit", "text.edit"), !several && altText], chosen ? [] : look, several ? alignments : [],
    [several && runs("arrange.group", "arrange.group", undefined, { keys: "Mod+Alt+G" }), group && runs("arrange.ungroup", "arrange.ungroup")], [slideComment],
    worded ? [slideLink, link !== null && { label: "context.linkOpen", do: () => void openAddress(link) }, link !== null && { label: "context.linkCopy", do: () => copyText(link) }] : [],
    chosen ? [] : [runs("context.animate", "view.pane", { pane: "animation" })], options, what === "picture" ? ofPicture : []);
}

/** The menu's lines for where the button was pressed. */
export function linesAt(kind: "docx" | "xlsx" | "pptx", place: Place): Line[] {
  switch (place.in) {
    case "cells": return ofCells(place);
    case "tab": return ofTab(place);
    case "words": return ofWords(place);
    case "object": return kind === "xlsx" ? sheetObject : wordObject(place.picture);
    case "strip": return ofStrip(place);
    case "shape": return ofShape(place);
    case "slide": return grouped([...takes(false), paste, pastePlain, deletes("edit.delete", false)], ofSlide, [transition], [slideComment], [under("view.guidesMenu", slides.guides)]);
  }
}
