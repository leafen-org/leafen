// A document edited, shown as if all its suggestions were accepted, or all rejected, while Review suggested edits previews
// it (EditorReview.tsx), as the original's: the words they put in kept or gone, those they took out gone or back, nothing
// marked, to read only. The engine has no way to show it so, so the file as saved is drawn by the light view over the
// editor, its suggestions settled one way (reading-doc.css), its page where the editor would draw it with no ruler, which
// the original hides meanwhile, the document's tabs beside it (firstLook.ts, changes-preview.css); what was typed and not
// yet saved is saved first and drawn as it comes. The editor takes no key or press meanwhile, and is as it was when the
// preview ends. The toolbar is the original's short one then (menus/word.ts wordPreviewTools), and the head's history and
// comments stand aside (changes-preview.css).
import { useEffect } from "react";
import { standAsEdited } from "./firstLook";
import { editorAside } from "./keysBack";
import { engineBase } from "./packages";
import { readInLight } from "./read";
import "./changes-preview.css";

type Run = (command: string, params?: object) => Promise<unknown>;

/** The ways the document is shown as if its suggestions were settled. */
export type AsIf = "accepted" | "rejected";

/** How long a save asked for as the preview opens is waited for, to draw what it saved. */
const savedWithin = 3_000;
/** How often the file is looked at for that save. */
const lookEvery = 150;

export function useChangesPreview(asIf: AsIf | null, bytes: () => Uint8Array | null, run: Run): void {
  useEffect(() => {
    const stage = asIf ? document.querySelector<HTMLElement>(".office-stage") : null;
    const first = bytes();
    if (!stage || !first) return;
    let live = true;
    const canvas = stage.querySelector<HTMLCanvasElement>(":scope > canvas");
    // No key goes to the editor from now on: what has the keys lets go of them.
    if (document.activeElement instanceof HTMLElement && stage.contains(document.activeElement)) document.activeElement.blur();
    editorAside(canvas, true);
    const root = document.createElement("main");
    root.className = `light changes-preview changes-${asIf}`;
    // The page at the size the editor shows it, not as wide as the window.
    root.dataset.fit = "down";
    stage.append(root);
    const placed = standAsEdited(root, { previewed: true });
    let drawing = Promise.resolve();
    const draw = (file: Uint8Array) => (drawing = drawing.then(async () => {
      const base = await engineBase();
      if (!live || !base) return;
      root.replaceChildren();
      await readInLight(base, "docx", file, "document.docx", document.documentElement.lang || "en", root, document.createElement("nav"), { changes: true });
      if (live) placed.place();
    }).catch(() => undefined));
    void draw(first);
    void run("file.save").catch(() => undefined);
    const since = Date.now();
    const look = window.setInterval(() => {
      const now = bytes();
      if (now && now !== first) {
        window.clearInterval(look);
        void draw(now);
      } else if (Date.now() - since > savedWithin) window.clearInterval(look);
    }, lookEvery);
    return () => {
      live = false;
      window.clearInterval(look);
      placed.stop();
      root.remove();
      editorAside(canvas, false);
    };
  }, [asIf, bytes, run]);
}
