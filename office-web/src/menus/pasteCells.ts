// Paste and Paste special in a workbook, by its lines and by the keys. The engine pastes its own last copy, and any other
// words as if they were typed; what was copied in another workbook's tab it has as words alone. So a paste asks first
// whose copy the clipboard has: the engine's own, one carried here from another tab (carriedCells.ts), pasted with its
// formulas and formats and by every line of Paste special, or words of another program, of which Paste special takes
// what there is: their values, turned too, but no formats, rules or widths.
import { copiedCells } from "@leafen/shared-web/copiedCells";
import { readPaste } from "@leafen/shared-web/copyParts";
import type { EngineControl } from "../engine";
import type { MessageKey } from "../i18n";
import { whyNot } from "../protectedSheet";
import { carriedLast, carriedOf, markIn, pasteCarried, printOf, turned, type CopiedCells, type Special } from "./carriedCells";
import { pressed } from "./keys";
import type { Here } from "./types";

type Run = (command: string, params?: object) => Promise<unknown>;
export type CellPasting = {
  /** Told of each copy made here: the engine's own till another is. */
  copied: (made: CopiedCells) => void;
  /** Pastes what the clipboard's `data` brings, or, with `special`, what Paste special takes of it. */
  paste: (data: DataTransfer, special?: Special) => Promise<unknown>;
  /** Paste special's lines, the clipboard read only where another program or tab may have put something on it since the copy here. */
  special: (special: Special) => Promise<unknown>;
  /** Watches the keys that paste: answers how to stop. */
  watch: (here: () => Here) => () => void;
};

/** How long the browser's paste follows its keys, in milliseconds; where it makes none of ⌘⇧V, the clipboard is read as a line of the menu reads it. */
const follows = 80;
const plainKeys = "Mod+Shift+V";

export function cellPasting({ control, run, region, tell }: {
  control: EngineControl;
  run: Run;
  /** What words are read in here, as the engine's paste takes it. */
  region: () => Promise<object>;
  tell: (said: MessageKey) => void;
}): CellPasting {
  // The engine's own last copy, and whether the person was elsewhere since, where something else may have been copied.
  let own: { mark: string; words: string } | null = null;
  let away = false;
  const isOwn = (html: string, text: string) => own !== null && (markIn(html) ? own.mark === markIn(html) : own.words === printOf(text));

  const words = async (html: string, text: string, special?: Special) => {
    const record = copiedCells();
    const read = { ...(await region()), ...(record ? { record } : {}) };
    if (!special) return run("edit.paste", { ...(text ? { text } : {}), ...(html ? { html } : {}), ...read });
    if (!text || ["formats", "validation", "columnWidths"].includes(special.what)) return tell("paste.onlyWords");
    return run("edit.paste", { text: special.transpose ? turned(text) : text, ...read });
  };
  const carried = async (cells: Parameters<typeof pasteCarried>[1], special?: Special) => {
    // The engine's own copy gives way to these.
    own = null;
    return pasteCarried(control.under, cells, special).catch((error: unknown) => tell(whyNot(error)));
  };
  const paste = async (data: DataTransfer, special?: Special) => {
    const [html, text] = [data.getData("text/html"), data.getData("text/plain")];
    if (special && !(await control.takes("edit.pasteSpecial", special))) return tell("menu.protectedSheet");
    if (isOwn(html, text)) return special ? run("edit.pasteSpecial", special) : words(html, text);
    const cells = carriedOf(html, text);
    return cells ? carried(cells, special) : words(html, text, special);
  };
  const special = async (wanted: Special) => {
    if (own && !away) return run("edit.pasteSpecial", wanted);
    const held = await readPaste();
    if (held) return paste(held, wanted);
    // The clipboard isn't the page's to read: the last cells copied in any workbook here are known all the same.
    const cells = carriedLast();
    if (cells && cells.mark !== own?.mark) return (await control.takes("edit.pasteSpecial", wanted)) ? carried(cells, wanted) : tell("menu.protectedSheet");
    return own ? run("edit.pasteSpecial", wanted) : tell("menu.pasteByKeys");
  };

  return {
    copied: ({ html, text }) => {
      if (!text) return;
      own = { mark: markIn(html), words: printOf(text) };
      away = false;
    },
    paste,
    special,
    watch: (here) => {
      const isItsOwn = (target: EventTarget | null) => target === document.body || (target instanceof Element && target.matches(".office-stage canvas, .office-stage > input"));
      // The keys that paste the values alone, till the browser's paste follows them.
      let plain = 0;
      const values = () => special({ what: "values" });
      const key = (event: KeyboardEvent) => {
        if (!pressed(plainKeys, event) || !isItsOwn(event.target) || here().boxed) return;
        // The browser goes on to paste: what it brings needs no leave of the person's to be read.
        event.stopImmediatePropagation();
        window.clearTimeout(plain);
        plain = window.setTimeout(() => ((plain = 0), void values()), follows);
      };
      // One let through to the engine, which has the keys in a box of its own.
      let handed: Event | null = null;
      const pasted = (event: ClipboardEvent) => {
        const data = event.clipboardData;
        if (event === handed || !data || !isItsOwn(event.target)) return;
        const wanted: Special | undefined = plain ? { what: "values" } : undefined;
        window.clearTimeout(plain);
        plain = 0;
        const [html, text] = [data.getData("text/html"), data.getData("text/plain")];
        if (here().boxed || (!wanted && (isOwn(html, text) || !carriedOf(html, text)))) return;
        event.preventDefault();
        event.stopImmediatePropagation();
        // Read now: the browser lets go of what the event brings when it ends.
        const kept = new DataTransfer();
        for (const [type, said] of [["text/plain", text], ["text/html", html]]) if (said) kept.setData(type, said);
        const { target } = event;
        void control.uiInspect().then((now) => {
          const { editor, dialog } = (now ?? {}) as { editor?: unknown; dialog?: unknown };
          if (!editor && !dialog) return paste(kept, wanted);
          handed = new ClipboardEvent("paste", { clipboardData: kept, bubbles: true, cancelable: true });
          target?.dispatchEvent(handed);
        }).catch(() => undefined);
      };
      const left = () => (away = true);
      window.addEventListener("keydown", key, true);
      window.addEventListener("paste", pasted, true);
      window.addEventListener("blur", left);
      document.addEventListener("visibilitychange", left);
      return () => {
        window.clearTimeout(plain);
        window.removeEventListener("keydown", key, true);
        window.removeEventListener("paste", pasted, true);
        window.removeEventListener("blur", left);
        document.removeEventListener("visibilitychange", left);
      };
    },
  };
}
