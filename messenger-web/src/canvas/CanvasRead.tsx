// A canvas read whole as it stands, nothing to write in — a template shown
// in its gallery (TemplateGallery.tsx) before it is used: its title and what
// it says now, drawn by the canvas's own parts from the server's HTML of it
// (parsed into those parts alone). Loaded apart, as a canvas is.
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

export default function CanvasRead({ t, id }: { t: Words; id: string }) {
  const [shown, setShown] = useState<{ title: string; html: string } | null>(null);
  const [why, setWhy] = useState("");
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    let alive = true;
    setWhy("");
    void callMethod("canvases.getContent", { canvas_id: id, content_type: "html" }).then((answer) => {
      if (!alive) return;
      if (!answer.ok) return setWhy(answer.error);
      // Its title first, as the canvas's own first line.
      const title = String(answer.title ?? "").replace(/[&<>"]/g, (one) => `&#${one.charCodeAt(0)};`);
      setShown({ title, html: `<h1>${title}</h1>${String(answer.content ?? "")}` });
    });
    return () => {
      alive = false;
    };
  }, [id, turn]);
  if (why) return <ReadFailed t={t} why={why} words={t("canvasFailed")} onRetry={() => setTurn(turn + 1)} />;
  if (!shown) return <div className="m-older" aria-busy="true" />;
  return (
    <div className="m-canvas-read">
      <Drawn t={t} html={shown.html} />
    </div>
  );
}
