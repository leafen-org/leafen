// The editor bound to a canvas's shared document (y-prosemirror): its words
// are the document's, undo takes back this screen's own changes alone, where
// each other person writing is shows as their caret, with their name over it
// as it moves, and the blocks others put in are lit (freshBlocks.ts).
import { Extension } from "@tiptap/core";
import { redo, undo, yCursorPlugin, ySyncPlugin } from "y-prosemirror";
import type { Awareness } from "y-protocols/awareness";
import type * as Y from "yjs";

import { nameColor } from "../nameColors";
import "./carets.css";

import { freshBlocks } from "./freshBlocks";
import { keptIDs } from "./keptIDs";
import { talkWords } from "./talkWords";
import { endUndoing, undoing } from "./undoing";

// The shared document's part the editor binds to, as the server names it.
export const FRAGMENT = "canvas";

// How long a caret at rest still says whose it is.
const NAMED = 3_000;

/** Another person's caret, in their own color; the server says whose each
 * screen is (its awareness's user ID). Their name stands over it as it moves,
 * and a dot once it rests. */
function carets(awareness: Awareness, name: (id: string) => string) {
  const moved = new Map<number, number>();
  const carets = new Map<number, HTMLElement>();
  const timers = new Map<number, number>();
  const rest = (client: number) => carets.get(client)?.classList.toggle("m-canvas-caret-named", Date.now() - (moved.get(client) ?? 0) < NAMED);
  const onMoves = ({ updated, removed }: { updated: number[]; removed: number[] }) => {
    for (const client of updated) {
      moved.set(client, Date.now());
      window.clearTimeout(timers.get(client));
      timers.set(client, window.setTimeout(() => rest(client), NAMED));
      rest(client);
    }
    for (const client of removed) {
      window.clearTimeout(timers.get(client));
      for (const kept of [moved, carets, timers]) kept.delete(client);
    }
  };
  awareness.on("change", onMoves);
  return {
    draw(user: { id?: string }, client: number) {
      const id = String(user.id ?? "");
      const caret = document.createElement("span");
      caret.className = "m-canvas-caret";
      caret.style.setProperty("--their-color", nameColor(id));
      const label = document.createElement("span");
      label.className = "m-canvas-caret-name";
      label.textContent = name(id);
      // Word joiners about the label keep the caret from breaking the line.
      caret.append("\u2060", label, "\u2060");
      carets.set(client, caret);
      rest(client);
      return caret;
    },
    end() {
      awareness.off("change", onMoves);
      timers.forEach((timer) => window.clearTimeout(timer));
    },
  };
}

type People = { awareness: Awareness; name: (id: string) => string };
type Fresh = { onAway: (some: boolean) => void; quiet: () => boolean };

export function shared(doc: Y.Doc, fresh: Fresh, people: People) {
  const fragment = doc.getXmlFragment(FRAGMENT);
  const theirs = carets(people.awareness, people.name);
  const cursors = yCursorPlugin(people.awareness, {
    cursorBuilder: theirs.draw,
    selectionBuilder: (user: { id?: string }) => ({ class: "m-canvas-their-pick", style: `--their-color: ${nameColor(String(user.id ?? ""))}` }),
  });
  return Extension.create({
    name: "shared",
    priority: 1000,
    addProseMirrorPlugins: () => [ySyncPlugin(fragment), cursors, undoing(fragment), freshBlocks(fresh.onAway, fresh.quiet), talkWords(), keptIDs()],
    addKeyboardShortcuts() {
      const back = () => (undo(this.editor.state), true);
      const on = () => (redo(this.editor.state), true);
      return { "Mod-z": back, "Mod-Shift-z": on, "Mod-y": on };
    },
    onDestroy() {
      endUndoing(this.editor.state);
      theirs.end();
    },
  });
}
