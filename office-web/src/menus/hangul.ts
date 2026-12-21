// Hangul files' menu bar: Google Docs' menus, in its order, each line
// running the command of rhwp-studio's that does it (the place of each of the
// studio's commands is docs' Hangul editor table); the studio's commands the
// original has no line for are found by the menus' search, by the studio's
// names (hangul-command-coverage.json).
import { accessibilityLine } from "./accessibilitySettings";
import { dashboardLine, editLines, emojiLine, fileMenu, helpMenuOf, voiceLine } from "./common";
import { named, under, type Do, type Here, type Line, type Menu, type Picture } from "./types";
import { t, type MessageKey } from "../i18n";
import { bulletMarks, greyed, paragraphSpace, sides, spacingOn, spacingValues, studio, studioKeys, studioLines, templates, ticked, viewOf } from "./hangulLines";

const is = (what: keyof Here) => (here: Here) => Boolean(here[what]);
const nowhere: Here = { picked: false, view: {} };
const pictureLabels = { drive: "insert.imageDrive", camera: "insert.imageCamera", url: "insert.imageUrl" } as const;

/** A picture from the computer, the drive, the camera or an address, which the studio's own Insert › Picture takes as its file chooser's (useHangulMenus.tsx). */
export const pictureFrom = (where: "computer" | "drive" | "camera" | "url"): Do => (doing) => {
  const take = (picture: Picture) => doing.run("insert:image", { picked: picture });
  if (where === "drive") doing.drivePicture?.(take);
  else if (where === "camera") doing.cameraPicture?.(take);
  else if (where === "url") doing.urlPicture?.(take);
  else doing.picture(take);
};
/** A paragraph's spacing or keeping set, or taken away where it is set. */
const paragraph = (name: "spacingBefore" | "spacingAfter" | "keepWithNext" | "keepLines" | "widowOrphan" | "pageBreakBefore", value: number | boolean): Do =>
  (doing) => {
    const now = viewOf(doing.here?.() ?? nowhere).para?.[name];
    return doing.run("ext:leafen-para", { [name]: typeof value === "number" ? (now ? 0 : value) : !now });
  };
const keeping = (name: "keepWithNext" | "keepLines" | "widowOrphan" | "pageBreakBefore") => (here: Here) => Boolean(viewOf(here).para?.[name]);
const spaced = (name: "spacingBefore" | "spacingAfter") => (here: Here) => Boolean(viewOf(here).para?.[name]);

/** Line and paragraph spacing, as the original's. */
export const spacingLines = (korean: boolean): Line[] => {
  const own = studioLines(korean);
  return [
    ...spacingValues.map(([label, text, value]): Line => ({
      label: label ?? "menu.item", ...(text ? { text } : {}), do: (doing) => doing.run("format:line-spacing", { value }), on: spacingOn(value), off: greyed("format:line-spacing"),
    })),
    "line",
    { label: "format.spaceBefore", textAt: (here) => t(spaced("spacingBefore")(here) ? "format.noSpaceBefore" : "format.spaceBefore"), do: paragraph("spacingBefore", paragraphSpace) },
    { label: "format.spaceAfter", textAt: (here) => t(spaced("spacingAfter")(here) ? "format.noSpaceAfter" : "format.spaceAfter"), do: paragraph("spacingAfter", paragraphSpace) },
    "line",
    studio("format.customSpacing", "format:para-shape"),
    "line",
    { label: "format.keepNext", do: paragraph("keepWithNext", true), on: keeping("keepWithNext") },
    { label: "format.keepLines", do: paragraph("keepLines", true), on: keeping("keepLines") },
    { label: "format.widows", do: paragraph("widowOrphan", true), on: keeping("widowOrphan") },
    { label: "format.pageBreakBefore", do: paragraph("pageBreakBefore", true), on: keeping("pageBreakBefore") },
    "line",
    own("format:line-spacing-increase"),
    own("format:line-spacing-decrease"),
  ];
};

/** A header's or a footer's templates, as the studio's Page menu lists them: for both sides, odd pages or even ones; and its own editing. */
const headerFooter = (part: "isHeader" | "isFooter", edit: string, korean: boolean): Line[] => [
  ...sides.map(({ to, label, ko }): Line => ({
    label: "menu.item", text: korean ? ko : label, off: greyed("page:apply-hf-template"),
    sub: templates[part].flatMap((name, at): Line[] => [
      ...(at === 1 || at === 6 ? ["line" as const] : []),
      {
        label: "menu.item", text: korean ? name.ko : name.label, ...(at >= 6 ? { hint: t("format.bold") } : {}),
        do: (doing) => doing.run("page:apply-hf-template", { isHeader: String(part === "isHeader"), applyTo: to, templateId: String(at) }),
      },
    ]),
  })),
  "line",
  studioLines(korean)(edit),
];

/** A style's list, as the original's: applied by its name, or made to look as the text where the caret is. */
const styleSub = (id: number, name: string): Line[] => [
  { label: "style.apply", textAt: () => t("style.applyNamed", { name }), do: (doing) => doing.run("format:apply-style", { styleId: id }), off: greyed("format:apply-style") },
  { label: "style.update", textAt: () => t("style.updateNamed", { name }), do: (doing) => doing.run("ext:leafen-style-update", { styleId: id }) },
];
/** The document's paragraph styles, as the studio's own style list has them, each with the original's list. */
export const styleLines = (here: Here): Line[] => (viewOf(here).styles ?? []).map(({ id, name }) => ({
  label: "menu.item", text: name, do: (doing) => doing.run("format:apply-style", { styleId: id }), on: () => viewOf(here).styleId === id,
  off: greyed("format:apply-style"), sub: styleSub(id, name),
}));
/** Format › Page orientation, as the original's window: the whole document's pages one way or the other. */
const orientation: Do = (doing) => doing.ask({
  title: "format.orientation",
  fields: [{
    name: "way", label: "ask.orientation", kind: "choice", value: "portrait",
    choices: (["portrait", "landscape"] as const).map((way) => ({ value: way, label: t(`orient.${way}` as MessageKey) })),
  }],
  press: "ask.ok",
  then: ({ way }) => doing.run("ext:leafen-orientation", { landscape: way === "landscape" }),
});
/** Tools › Word count, as the original's window. */
const wordCount: Do = async (doing) => {
  const counted = (await doing.run("ext:leafen-count")) as Record<string, number> | undefined;
  if (!counted) return;
  doing.ask({
    title: "tools.wordCount", fields: [], press: "ask.done", then: () => undefined,
    told: ([["count.pages", "pages"], ["count.words", "words"], ["count.letters", "charactersWithSpaces"], ["count.lettersOnly", "characters"]] as [MessageKey, string][])
      .map(([label, name]) => [label, String(counted[name])]),
  });
};

export function hangulMenus({ korean, hwpx }: { korean: boolean; hwpx: boolean }): Menu[] {
  const own = studioLines(korean);
  const captions = ["top", "lt", "lm", "lb", "rt", "rm", "rb", "bottom"].map((side) => own(`insert:caption-${side}`));
  return [
    fileMenu({
      blank: "kind.hwp",
      formats: [
        // The file's own format is the drive's file itself, as Word's own; the other, as the studio writes it, at once as
        // the original downloads (the studio's own Save As in a format asks a name and a password first: the menus' search finds it).
        hwpx ? { label: "format.hwp", do: (doing) => doing.keep("hwp", {}, "hwp") } : { label: "format.hwp", do: ({ page }) => page.download() },
        hwpx ? { label: "format.hwpx", do: ({ page }) => page.download() } : { label: "format.hwpx", do: (doing) => doing.keep("hwpx", {}, "hwpx") },
        studio("format.doc", "file:export-doc"),
        { label: "format.pdf", do: ({ asPdf }) => asPdf("keep") },
        studio("format.html", "file:export-html"),
      ],
      setup: studio("menu.pageSetup", "file:page-setup"),
    }),
    {
      label: "menu.edit",
      lines: [
        ...editLines("edit:delete").map((line): Line => {
          if (line === "line" || !line.do) return line;
          // Undo, redo, select all and delete are the studio's commands, by its keys; the clipboard's, the menus' own.
          const command = { "menu.undo": "edit:undo", "menu.redo": "edit:redo", "menu.selectAll": "edit:select-all", "menu.delete": "edit:delete" }[line.label as string];
          return command ? studio(line.label, command) : line;
        }),
        "line",
        studio("menu.findReplace", "edit:find-replace"),
      ],
    },
    {
      label: "menu.view",
      lines: [
        under("menu.comments", [
          studio("view.hideComments", "view:memo-visibility"),
          studio("view.allComments", "view:memo-list"),
          { label: "menu.driveComments", do: ({ page }) => page.comment() },
        ]),
        "line",
        // The studio has no command for its rulers: the page shows or hides them in its frame (useHangulMenus.tsx).
        { label: "view.ruler", on: (here) => viewOf(here).ruler !== false, do: (doing) => doing.run("ext:leafen-ruler", { shown: viewOf(doing.here?.() ?? nowhere).ruler === false }) },
        // The original's one line, as the studio's two marks.
        under("view.marks", [own("view:ctrl-mark", undefined, { on: ticked("view:ctrl-mark") }), own("view:para-mark", undefined, { on: ticked("view:para-mark") })]),
        "line",
        { label: "view.fullScreen", do: ({ page }) => page.fullScreen() },
      ],
    },
    {
      label: "menu.insert",
      lines: [
        under("insert.image", [{ label: "insert.imageUpload", do: pictureFrom("computer"), off: greyed("insert:image") }, "line",
          ...(["drive", "camera", "url"] as const).map((where): Line => ({ label: pictureLabels[where], do: pictureFrom(where), off: greyed("insert:image") }))]),
        {
          label: "insert.table", off: greyed("table:create"),
          sub: [{ label: "insert.table", grid: (rows, cols) => (doing) => doing.run("ext:leafen-table", { rows, cols }) }, "line", own("table:create")],
        },
        studio("insert.link", "insert:hyperlink"),
        under("insert.drawing", [own("insert:shape"), studio("insert.textBox", "insert:textbox")]),
        under("insert.symbols", [
          { label: "insert.emoji", sub: [emojiLine((text) => (doing) => doing.run("ext:leafen-paste", { text }))] },
          studio("insert.symbol", "insert:symbols"),
        ]),
        studio("insert.equation", "insert:equation"),
        "line",
        { label: "insert.horizontalLine", do: (doing) => doing.run("ext:leafen-line"), off: (here) => Boolean(viewOf(here).boxed) },
        under("insert.break", [
          studio("insert.pageBreak", "page:break"),
          studio("insert.columnBreak", "page:column-break"),
          "line",
          own("page:section-settings"),
        ]),
        studio("insert.bookmark", "insert:bookmark"),
        under("insert.pageParts", [
          under("insert.header", headerFooter("isHeader", "page:header-create", korean)),
          under("insert.footer", headerFooter("isFooter", "page:footer-create", korean)),
          under("insert.caption", [...captions, "line", own("insert:caption-none")]),
          under("insert.pageNumbers", [
            studio("insert.numberHere", "page:insert-field-pagenum"),
            studio("insert.pageCount", "page:insert-field-totalpage"),
            "line",
            own("page:new-page-num"),
          ]),
          studio("insert.footnote", "insert:footnote"),
          studio("insert.endnote", "insert:endnote"),
        ]),
        "line",
        studio("insert.comment", "insert:memo-here"),
      ],
    },
    {
      label: "menu.format",
      lines: [
        under("format.text", [
          studio("format.bold", "format:bold", undefined, { on: is("bold") }),
          studio("format.italic", "format:italic", undefined, { on: is("italic") }),
          studio("format.underline", "format:underline", undefined, { on: is("underline") }),
          studio("format.strike", "format:strikethrough", undefined, { on: is("strike") }),
          studio("format.superscript", "format:superscript", undefined, { on: is("superscript") }),
          studio("format.subscript", "format:subscript", undefined, { on: is("subscript") }),
          "line",
          under("format.size", [studio("format.larger", "format:font-size-increase"), studio("format.smaller", "format:font-size-decrease")]),
          under("format.letters", (["lower", "upper", "title"] as const).map((mode): Line => ({
            label: ({ lower: "format.lower", upper: "format.upper", title: "format.titleCase" } as const)[mode], do: (doing) => doing.run("ext:leafen-case", { mode }), off: (here) => Boolean(viewOf(here).apart),
          }))),
          "line",
          studio("format.fontWindow", "format:char-shape"),
        ]),
        under("format.paragraphStyles", (here) => [...styleLines(here).map((line): Line => (line === "line" ? line : { ...line, do: undefined })), "line", own("format:style-dialog")]),
        under("format.align", [
          studio("format.left", "format:align-left", undefined, { on: (here) => here.align === "left" }),
          studio("format.center", "format:align-center", undefined, { on: (here) => here.align === "center" }),
          studio("format.right", "format:align-right", undefined, { on: (here) => here.align === "right" }),
          studio("format.justify", "format:align-justify", undefined, { on: (here) => here.align === "justify" }),
          own("format:align-distribute", undefined, { on: (here) => here.align === "distribute" }),
          "line",
          studio("format.indent", "format:level-increase"),
          studio("format.outdent", "format:level-decrease"),
          studio("format.indentOptions", "format:para-shape"),
        ]),
        under("format.spacing", spacingLines(korean)),
        under("format.columns", [
          ...(["1", "2", "3"] as const).map((count) => named(count, `page:col-${count}`, undefined, { off: greyed(`page:col-${count}`), keys: studioKeys(`page:col-${count}`) })),
          own("page:col-left"),
          own("page:col-right"),
          "line",
          studio("format.moreColumns", "page:col-settings"),
        ]),
        under("format.lists", listLines),
        "line",
        under("format.pageNumbers", [studio("insert.numberHere", "page:insert-field-pagenum"), studio("insert.pageCount", "page:insert-field-totalpage"), "line", own("page:new-page-num")]),
        { label: "format.orientation", do: orientation },
        "line",
        under("format.table", tableLines(korean), { off: (here) => !here.table }),
        under("format.image", imageLines(korean), { off: (here) => !here.picture }),
        under("format.borders", [own("page:page-border")]),
        "line",
        studio("format.clear", "ext:leafen-clear", undefined, { off: (here) => Boolean(here.nothing), keys: "Mod+\\", own: true }),
      ],
    },
    {
      label: "menu.tools",
      lines: [
        { label: "tools.wordCount", keys: "Mod+Shift+C", own: true, do: wordCount },
        "line",
        voiceLine("tools.voice"),
        "line",
        { label: "tools.notifications", do: ({ page }) => page.notifications() },
        studio("tools.preferences", "tool:options"),
        accessibilityLine("hwp"),
        "line",
        dashboardLine,
      ],
    },
    helpMenuOf("help.documents"),
  ];
}

/** Bullets and numbering: the studio's numbered list's window, its bulleted list's marks, and no list. */
export const bulletLines: Line[] = [
  { label: "format.bullets", symbols: { chars: bulletMarks.map((mark) => [mark, mark]), pick: (mark) => (doing) => doing.run("format:apply-bullet", { bulletChar: mark }) } },
];
const listLines: Line[] = [
  studio("format.numbers", "format:para-num-shape"),
  under("format.bullets", bulletLines, { off: greyed("format:apply-bullet") }),
  "line",
  { label: "format.noList", off: (here) => !here.bullets && !here.numbering, do: (doing) => doing.run(doing.here?.().bullets ? "format:toggle-bullet" : "format:toggle-numbering") },
];

/** Format › Table, where the caret is in one: the original's lines, then the studio's own for a table. */
function tableLines(korean: boolean): Line[] {
  const own = studioLines(korean);
  return [
    studio("table.rowAbove", "table:insert-row-above"),
    studio("table.rowBelow", "table:insert-row-below"),
    studio("table.columnLeft", "table:insert-col-left"),
    studio("table.columnRight", "table:insert-col-right"),
    "line",
    studio("table.deleteRow", "table:delete-row"),
    studio("table.deleteColumn", "table:delete-col"),
    studio("table.delete", "table:delete"),
    "line",
    studio("table.evenRows", "table:cell-height-equal"),
    studio("table.evenColumns", "table:cell-width-equal"),
    "line",
    studio("table.merge", "table:cell-merge"),
    studio("table.split", "table:cell-split"),
    "line",
    studio("table.properties", "table:cell-props"),
    own("table:border-each"),
    own("table:border-one"),
    "line",
    own("table:insert-row-col"),
    own("table:delete-row-col"),
  ];
}

/** Format › Image, where a picture is chosen: its rotation and flip, its options, as the studio has them. */
function imageLines(korean: boolean): Line[] {
  const own = studioLines(korean);
  return [
    under("format.rotate", [own("insert:rotate-cw"), own("insert:rotate-ccw"), "line", own("insert:flip-horz"), own("insert:flip-vert")]),
    "line",
    own("format:object-properties"),
  ];
}

