// Hangul files' toolbar: Google Docs' tools, in its order, each running the
// command of rhwp-studio's that does it, or the office's own for what the
// studio's toolbox does without one (studio-menus.js).
import { fontLines } from "./common";
import { bulletLines, pictureFrom, spacingLines, styleLines } from "./hangul";
import { studio, studioName, viewOf } from "./hangulLines";
import type { Doing, Here, Line, Tool } from "./types";

/** The fonts Hangul documents are mostly written in, beside the office's own list: rhwp's toolbox's first. */
const hangulFonts = ["함초롬바탕", "함초롬돋움", "나눔고딕", "나눔명조"];

/** The zoom as the original lists it: fitting first, then the sizes the studio has; and its own zooming in and out. */
const zooms = (korean: boolean): Line[] => [
  studio("view.fit", "view:zoom-fit-page", undefined, { text: studioName("view:zoom-fit-page", korean), label: "menu.item" }),
  studio("view.pageWidth", "view:zoom-fit-width", undefined, { text: studioName("view:zoom-fit-width", korean), label: "menu.item" }),
  ...[50, 75, 100, 125, 150, 200].map((value): Line => studio("menu.item", `view:zoom-${value}`, undefined, { text: `${value}%` })),
  "line",
  studio("view.zoomIn", "view:zoom-in"),
  studio("view.zoomOut", "view:zoom-out"),
];
const aligns = [["left", "format.left"], ["center", "format.center"], ["right", "format.right"], ["justify", "format.justify"]] as const;

export function hangulTools(korean: boolean): Tool[] {
  return [
    { icon: "undo", label: "menu.undo", do: (doing) => doing.run("edit:undo") },
    { icon: "redo", label: "menu.redo", do: (doing) => doing.run("edit:redo") },
    { icon: "print", label: "menu.print", keys: "Mod+P", do: ({ asPdf }) => asPdf("print") },
    { icon: "paint", label: "tool.paint", do: (doing) => doing.run("edit:format-copy") },
    { shown: (here) => `${Math.round((viewOf(here).zoom ?? 1) * 100)}%`, label: "view.zoom", width: 75, lines: zooms(korean) },
    "line",
    { shown: (here) => here.style ?? "", label: "format.paragraphStyles", width: 122, lines: styleLines },
    "line",
    {
      shown: (here) => here.font ?? "", label: "tool.font", width: 97,
      lines: fontLines((name) => ({ label: "menu.item", text: name, do: (doing) => doing.run("ext:leafen-char", { font: name }), on: (here) => here.font === name }), hangulFonts),
    },
    "line",
    {
      number: (here) => here.size, label: "tool.size", set: (size) => (doing) => doing.run("ext:leafen-char", { size }),
      less: (doing) => doing.run("format:font-size-decrease"), more: (doing) => doing.run("format:font-size-increase"),
    },
    "line",
    { icon: "bold", label: "format.bold", keys: "Mod+B", do: (doing) => doing.run("format:bold"), on: (here) => Boolean(here.bold) },
    { icon: "italic", label: "format.italic", keys: "Mod+I", do: (doing) => doing.run("format:italic"), on: (here) => Boolean(here.italic) },
    { icon: "underline", label: "format.underline", keys: "Mod+U", do: (doing) => doing.run("format:underline"), on: (here) => Boolean(here.underline) },
    {
      icon: "textColour", label: "tool.textColour",
      lines: [{ label: "tool.textColour", colour: { current: (here) => here.colours?.text, pick: (colour) => (doing) => doing.run("ext:leafen-char", { color: colour ? `#${colour}` : null }) } }],
    },
    {
      icon: "highlight", label: "tool.highlight",
      lines: [{ label: "tool.highlight", colour: { none: "colour.none", current: (here) => here.colours?.fill, pick: (colour) => (doing) => doing.run("ext:leafen-highlight", { color: colour ? `#${colour}` : null }) } }],
    },
    "line",
    { icon: "link", label: "tool.insertLink", do: (doing) => doing.run("insert:hyperlink") },
    { icon: "comment", label: "tool.addComment", do: (doing) => doing.run("insert:memo-here") },
    { icon: "image", label: "tool.insertImage", do: pictureFrom("computer") },
    "line",
    {
      icon: "left", label: "format.align",
      lines: [{
        label: "format.align",
        icons: aligns.map(([icon, label]) => ({ icon, label, do: (doing: Doing) => doing.run(`format:align-${icon}`), on: (here: Here) => (here.align ?? "justify") === icon })),
      }],
    },
    { icon: "spacing", label: "format.spacing", lines: spacingLines(korean) },
    { icon: "bullets", label: "tool.bulletsDo", do: (doing) => doing.run("format:toggle-bullet"), listLabel: "tool.bulletsMenu", lines: bulletLines },
    { icon: "numbering", label: "tool.numbersDo", do: (doing) => doing.run("format:toggle-numbering"), listLabel: "tool.numbersMenu", lines: [studio("format.numbers", "format:para-num-shape")] },
    { icon: "outdent", label: "format.outdent", do: (doing) => doing.run("format:level-decrease") },
    { icon: "indent", label: "format.indent", do: (doing) => doing.run("format:level-increase") },
    { icon: "clear", label: "format.clear", do: (doing) => doing.run("ext:leafen-clear") },
  ];
}

