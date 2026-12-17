// A document opened large, as Slack's: over everything, who sent it, when and
// its name at the top with ✕; its pages drawn on paper — a Word, Excel,
// PowerPoint or Hangul file by the office's reading module, the one the
// drive's preview reads with (shared-web officeReading.ts), a PDF's pages as
// the server draws them (files.info's page_sizes, file_pdf.go) —; at the
// bottom left zooming out and in, its size between, and below downloading
// it. The view stands at once, the pages drawn as they come. Esc closes.
import { useEffect, useRef, useState } from "react";
import { drawOfficeFile, officeReadingOf } from "@leafen/shared-web/officeReading";

import { callMethod } from "./api";
import * as I from "./icons";
import type { ShownFile } from "./MessageFiles";
import { clockShape } from "./myPrefs";
import { Avatar } from "./ui";
import type { Words } from "./words";

/** Slack's sizes, and a page's width at 100% as the drive's preview draws one. */
const ZOOMS = [50, 75, 90, 100, 125, 150, 200, 300, 400];
const PAGE_WIDTH = 800;

type Pages = [number, number][];

/** A PDF's page as the server draws it, as wide as it shows on this screen (in steps, so a size kept is used again). */
function pageAddress(url: string, page: number, width: number): string {
  const pixels = Math.min(2400, Math.ceil((width * window.devicePixelRatio) / 200) * 200);
  return `${url}${url.includes("?") ? "&" : "?"}page=${page}&width=${pixels}`;
}

export function DocumentViewer(props: { t: Words; language: string; file: ShownFile; sender: string; at?: Date; onClose: () => void }) {
  const { t, file, onClose } = props;
  const reading = officeReadingOf(file.name, file.mimetype);
  const sheet = reading?.kind === "xlsx";
  const [zoom, setZoom] = useState(100);
  const [drawn, setDrawn] = useState<"reading" | "drawn" | "failed">("reading");
  const [pages, setPages] = useState<Pages | null>(null);
  const root = useRef<HTMLDivElement>(null);
  const tabs = useRef<HTMLElement>(null);
  useEffect(() => {
    const keys = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    window.addEventListener("keydown", keys);
    return () => window.removeEventListener("keydown", keys);
  }, [onClose]);
  useEffect(() => {
    let live = true;
    let letGo: (() => void) | null = null;
    const at = root.current;
    const bar = tabs.current;
    if (reading && at && bar) {
      (async () => {
        const answer = await fetch(file.url, { credentials: "same-origin" });
        if (!answer.ok) throw new Error(`file: ${answer.status}`);
        const bytes = new Uint8Array(await answer.arrayBuffer());
        if (!live) return;
        const done = await drawOfficeFile(reading, bytes, file.name, props.language, at, bar);
        if (!live) return done?.();
        letGo = done;
        setDrawn(done ? "drawn" : "failed");
      })().catch(() => live && setDrawn("failed"));
    } else {
      void callMethod("files.info", { file: file.id, pages: "true" }).then((answer) => {
        if (!live) return;
        const sizes = answer.ok ? (answer.file as { page_sizes?: Pages }).page_sizes : undefined;
        setPages(sizes?.length ? sizes : null);
        setDrawn(sizes?.length ? "drawn" : "failed");
      });
    }
    return () => {
      live = false;
      letGo?.();
      at?.replaceChildren();
      bar?.replaceChildren();
    };
    // One drawing for the file; its address changing anew draws nothing again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [file.id]);
  // The drawing fits its pages to its width as it changes.
  useEffect(() => void window.dispatchEvent(new Event("resize")), [zoom]);
  const width = (PAGE_WIDTH * zoom) / 100;
  const step = (by: number) => setZoom((now) => ZOOMS[Math.max(0, Math.min(ZOOMS.length - 1, ZOOMS.indexOf(now) + by))] ?? now);
  const when = props.at ? new Intl.DateTimeFormat(props.language, { month: "long", day: "numeric", ...clockShape() }).format(props.at) : "";
  return (
    <div className="m-viewer" role="dialog" aria-label={file.name}>
      <div className="m-viewer-head">
        <Avatar name={props.sender} size={36} />
        <span className="m-viewer-who">
          <strong>{props.sender}</strong>
          <small>{when ? `${when} – ${file.name}` : file.name}</small>
        </span>
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={onClose}><I.Close size={20} /></button>
      </div>
      <div className="m-viewer-stage m-document-stage">
        <div className={sheet ? "m-document m-document-sheet" : "m-document"} style={sheet ? undefined : { width }}>
          {drawn !== "drawn" && <p className="m-document-note" role="status">{t(drawn === "failed" ? "filePreviewFailed" : "loadingWord")}</p>}
          {reading ? (
            <>
              <div className="light" ref={root} style={sheet ? { zoom: zoom / 100 } : undefined} />
              <nav className="sheets" ref={tabs} hidden={!sheet} />
            </>
          ) : (
            pages?.map(([across, down], page) => (
              <img key={page} className="m-document-page" src={pageAddress(file.url, page, width)} alt="" loading={page < 2 ? "eager" : "lazy"}
                style={{ aspectRatio: `${across} / ${down}` }} />
            ))
          )}
        </div>
        <div className="m-document-zoom">
          <button type="button" aria-label={t("zoomOut")} title={t("zoomOut")} disabled={zoom === ZOOMS[0]} onClick={() => step(-1)}>−</button>
          <select aria-label={t("zoom")} value={zoom} onChange={(event) => setZoom(Number(event.target.value))}>
            {ZOOMS.map((size) => <option key={size} value={size}>{size}%</option>)}
          </select>
          <button type="button" aria-label={t("zoomIn")} title={t("zoomIn")} disabled={zoom === ZOOMS.at(-1)} onClick={() => step(1)}>+</button>
        </div>
      </div>
      <div className="m-viewer-bar">
        <span className="m-viewer-gap" />
        <a className="m-viewer-button" href={file.download} download={file.name}><I.Download size={16} />{t("download")}</a>
      </div>
    </div>
  );
}
