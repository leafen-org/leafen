// Where each of an engine's commands is reached in the office's menu bar and
// toolbar: every line and tool is done once with a stand-in that notes the
// commands it runs, over a few places the person may be at (lines differ in a
// table, on a picked object). The table of the engines' commands
// (command-coverage.json, scripts/command-coverage.mjs) is made from it, and a
// check that every command is in that table and every place it names is still
// in the menus walks the same way.
import { linesOf, type Ask, type Doing, type Here, type Lines, type Menu, type Page, type Tool } from "./types";

/** The places each command is run from: "menu:<label key> › …" or "tool:<label key>". */
export type Reach = Map<string, Set<string>>;

const base: Here = { picked: false, view: {} };

/** The places the walk stands at: nothing picked, an object picked, in a table, a slide with its layouts, a presentation's theme builder. */
export const walkedAt: Here[] = [
  base,
  { ...base, picked: true },
  { ...base, table: true },
  { ...base, picked: true, table: true, layouts: ["Title Slide", "Title and Content", "Blank"] },
  { ...base, view: { master: true, built: { layout: "Blank" } } },
];

/** What a presentation's Motion side sheet does to what is animated. */
const animated = ["animation.set", "animation.add", "animation.remove", "animation.move", "animation.timing", "animation.options"];
const page = new Proxy({} as Page, { get: () => () => undefined });

/** Commands a line runs only to read where the person is (a sheet's insert row below reads the selection) or the workbook's region, or to close what a reading opened: not reached by it. */
const reads = new Set(["app.region", "document.inspect", "document.selection", "document.paragraph", "cell.get", "list.get", "selection.stats", "developer.control", "layout.section", "fields.selected", "ui.backstage"]);

/** The values a small window would be given: each field's own, else its first choice, else one. */
function answered(window: Ask): Record<string, string> {
  return Object.fromEntries(window.fields.map((field) => [field.name, field.value ?? field.choices?.[0]?.value ?? (field.kind === "number" ? String(field.least ?? 1) : "1")]));
}

/** The commands a menu bar and a toolbar run, by where each is run from. */
export async function reachOf(menus: Menu[], tools: Tool[]): Promise<Reach> {
  const reach: Reach = new Map();
  const note = (command: string, place: string) => {
    if (!reach.has(command)) reach.set(command, new Set());
    reach.get(command)!.add(place);
  };
  const doing = (place: string, here: Here, finishing: string[] = []): Doing => {
    const stand: Doing = {
      run: (command) => (reads.has(command) || finishing.includes(command) || note(command, place), Promise.resolve(undefined)),
      ask: (window) => void Promise.resolve().then(() => window.then(answered(window))).catch(() => undefined),
      keep: (command) => note(command, place),
      made: async (_path, command) => (finishing.includes(command) || note(command, place), null),
      // File › Import's file, a CSV, its rows put in as the window's first choices say (sheetImport.ts).
      driveFile: (_types, _title, then) =>
        void Promise.resolve().then(() => then({ id: "file", name: "rows.csv", mimeType: "text/csv" }, new TextEncoder().encode("a,b\n1,2"))).catch(() => undefined),
      asPdf: () => undefined,
      picture: (then) => void Promise.resolve().then(() => then({ name: "picture.png", mime: "image/png", base64: "" })).catch(() => undefined),
      // As the menus' own clipboard lines run them (useMenus.tsx).
      paste: (plain) => note(plain ? "edit.pasteText" : "edit.paste", place),
      copied: (cut) => (note("edit.copy", place), cut && note("edit.cut", place)),
      search: () => undefined,
      // A line drawn on a slide is made of the points the pointer put (SlideDrawing.tsx).
      draw: () => note("shape.freeform", place),
      // The find and replace window's own commands (FindReplace.tsx), of whichever engine has each.
      // The page's link box (LinkBox.tsx) puts links in by the kind's command: insert.link, or a slide's insert.hyperlink.
      // A sheet's note box (NoteBox.tsx) keeps a note by review.newNote and takes a cleared one away by review.deleteComment.
      note: () => (note("review.newNote", place), note("review.deleteComment", place)),
      split: () => note("data.textToColumns", place),
      // The emoji window's pick (useLineBoxes.tsx) goes in as the kind's words do; in a sheet it is typed in the cell, as Symbol puts one in.
      emoji: () => {
        for (const command of ["text.insert", "insert.symbol", "ext:leafen-paste"]) note(command, place);
      },
      link: () => {
        for (const command of ["insert.link", "insert.hyperlink"]) note(command, place);
      },
      findReplace: () => {
        for (const command of ["edit.find", "edit.findNext", "edit.findPrevious", "edit.replace", "edit.replaceAll", "text.find", "text.replace"]) note(command, place);
      },
      // Smart chips' windows (useChipWindows.tsx): a chip picked, a dropdown's options saved, and what each side sheet runs.
      chips: {
        pick: (_kind, then) => void Promise.resolve().then(() => then({ kind: "person", name: "Ada", url: "mailto:ada@example.test" })).catch(() => undefined),
        dropdown: (then) => void Promise.resolve().then(() => then(["One"])).catch(() => undefined),
        panel: (which) => {
          const runs = { variables: ["file.properties", "insert.field", "references.updateFields"], extract: ["cell.set"], questions: [], templates: [], columnStats: [],
            accessibility: ["file.accessibility", "review.accessibility", "review.checkAccessibility"],
            cleanup: ["range.setValues", "home.deleteRows"], themeColours: ["design.colors"], linkedObjects: [], prebuilt: [],
            // A chart's own commands stay found by their names, for the chart chosen: the line that opens its editor puts another in.
            chart: [], themes: ["pageLayout.theme", "design.theme", "design.browseTheme"],
            rules: ["home.conditionalFormat", "home.manageRules", "home.clearRules"],
            motion: animated, animation: animated,
            transition: ["transition.set", "transition.options", "transition.timing", "transition.applyAll"] }[which];
          for (const command of runs) note(command, place);
        },
        // A presentation's Edit guides window moves, takes away and adds guides (GuidesWindow.tsx).
        window: () => ["guide.move", "guide.delete", "guide.add"].forEach((command) => note(command, place)),
        engine: (command) => (reads.has(command) || finishing.includes(command) || note(command, place), Promise.resolve(undefined)),
        person: () => Promise.resolve(null),
      },
      page,
      here: () => here,
    };
    return stand;
  };
  const done = async (act: ((doing: Doing) => unknown) | undefined, place: string, here = base, finishing?: string[]) => {
    if (!act) return;
    await Promise.resolve().then(() => act(doing(place, here, finishing))).catch(() => undefined);
    // What a small window or a picture runs comes after a turn.
    await new Promise((settle) => setTimeout(settle, 0));
  };
  const walk = async (lines: Lines | undefined, path: string) => {
    for (const here of walkedAt) {
      for (const line of linesOf(lines, here)) {
        if (line === "line") continue;
        const place = `${path} › ${line.label}${line.text ? `(${line.text})` : ""}`;
        await done(line.do, place, here, line.finishing);
        if (line.grid) await done(line.grid(2, 2), place);
        if (line.colour) {
          await done(line.colour.pick("#000000"), place); // check-colors: data — any colour, to see what picking one runs
          await done(line.colour.pick(null), place);
        }
        if (line.symbols) await done(line.symbols.pick(line.symbols.chars[0][1]), place);
        for (const one of line.icons ?? []) await done(one.do, place);
        for (const tile of line.tiles ?? []) await done(tile.do, place);
        for (const tile of line.drawn?.tiles ?? []) await done(tile.do, tile.layout ? `${place}(${tile.layout})` : place);
        if (line.sub) await walk(line.sub, place);
      }
    }
  };
  for (const menu of menus) await walk(menu.lines, `menu:${menu.label}`);
  for (const tool of tools) {
    if (tool === "line" || "told" in tool || "lock" in tool) continue;
    const place = `tool:${tool.label}`;
    if ("do" in tool) await done(tool.do, place);
    if ("lines" in tool && tool.lines) await walk(tool.lines, place);
    if ("set" in tool) {
      await done(tool.set(12), place);
      await done(tool.less, place);
      await done(tool.more, place);
    }
  }
  return reach;
}
