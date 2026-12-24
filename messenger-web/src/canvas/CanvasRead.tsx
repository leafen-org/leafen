// A canvas read whole as it stands, nothing to write in — a template shown
// in its gallery (TemplateGallery.tsx) before it is used: its title and what
// it says now, drawn by the canvas's own parts from the server's HTML of it
// (parsed into those parts alone), or from ours for one of the messenger's
// own (builtInTemplates.ts). Loaded apart, as a canvas is.
import { EditorContent, useEditor } from "@tiptap/react";
import { useEffect, useMemo, useState } from "react";

import { callMethod } from "../api";
import { ReadFailed } from "../FailedLine";
import type { Words } from "../words";
import { canvasExtensions } from "./schema";
import "./canvas.css";

function Drawn({ t, html }: { t: Words; html: string }) {
  const extensions = useMemo(() => canvasExtensions(false), []);
  const editor = useEditor({ extensions, content: html, editable: false, immediatelyRender: true, editorProps: { attributes: { class: "m-canvas-words", "aria-label": t("canvas") } } });
  return <EditorContent editor={editor} />;
}

// The server's HTML writes a checklist as GFM does, a box at the head of each
// item; the canvas's own parts read one marked as theirs.
function checklists(html: string): string {
  if (!html.includes('type="checkbox"')) return html;
  const page = new DOMParser().parseFromString(html, "text/html");
  for (const box of page.querySelectorAll('li > input[type="checkbox"]')) {
    const item = box.parentElement!;
    item.parentElement?.setAttribute("data-type", "taskList");
    item.setAttribute("data-type", "taskItem");
    item.setAttribute("data-checked", String(box.hasAttribute("checked")));
    box.remove();
  }
  return page.body.innerHTML;
}

const titled = (title: string, html: string) => ({ title, html: `<h1>${title.replace(/[&<>"]/g, (one) => `&#${one.charCodeAt(0)};`)}</h1>${html}` });

export default function CanvasRead({ t, id, built }: { t: Words; id: string; built?: { title: string; html: string } }) {
  const [read, setShown] = useState<{ title: string; html: string } | null>(null);
  const [why, setWhy] = useState("");
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    if (built) return;
    let alive = true;
    setWhy("");
    void callMethod("canvases.getContent", { canvas_id: id, content_type: "html" }).then((answer) => {
      if (!alive) return;
      if (!answer.ok) return setWhy(answer.error);
      // Its title first, as the canvas's own first line.
      setShown(titled(String(answer.title ?? ""), checklists(String(answer.content ?? ""))));
    });
    return () => {
      alive = false;
    };
  }, [id, turn, built]);
  const shown = built ? titled(built.title, built.html) : read;
  if (why) return <ReadFailed t={t} why={why} words={t("canvasFailed")} onRetry={() => setTurn(turn + 1)} />;
  if (!shown) return <div className="m-older" aria-busy="true" />;
  return (
    <div className="m-canvas-read">
      <Drawn t={t} html={shown.html} />
    </div>
  );
}
