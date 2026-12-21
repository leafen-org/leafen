// A document opened large, as Slack's: a Word, Excel, PowerPoint or Hangul
// file's pages on paper, drawn by the office's reading module, the one the
// drive's preview reads with (shared-web officeReading.ts) — at the bottom
// left zooming out and in, its size between, at the bottom right which page
// it is at —, or a PDF's as the server draws them (files.info's page_sizes,
// file_pdf.go), its pages small down the left, the one read marked. The view
// stands at once, the pages drawn as they come.
import { useEffect, useRef, useState } from "react";
import { drawOfficeFile, OFFICE_DRAWN_MOST, officeReadingOf } from "@leafen/shared-web/officeReading";

import { callMethod } from "./api";
import { plainRefusalOf, whyFileWontOpen } from "./hostRefusal";
import type { ShownFile } from "./MessageFiles";
import { ShareWhy } from "./ShareWhy";
import type { Words } from "./words";

/** Slack's sizes, and a page's width at 100%: a letter's, as a screen has it. */
const ZOOMS = [50, 75, 90, 100, 125, 150, 200, 300, 400];
const PAGE_WIDTH = 816;
// A small page's width, as it is drawn for the widest screen.
const SMALL_WIDTH = 178;

type Pages = [number, number][];

/** A PDF's page as the server draws it, as wide as it shows on this screen (in steps, so a size kept is used again). */
export function pageAddress(url: string, page: number, width: number): string {
  const pixels = Math.min(2400, Math.ceil((width * window.devicePixelRatio) / 200) * 200);
  return `${url}${url.includes("?") ? "&" : "?"}page=${page}&width=${pixels}`;
}

/** Which of the pages drawn in a scrolled place is read: the last begun above its middle. */
function pageAt(place: HTMLElement, pages: Element[]): number {
  const middle = place.getBoundingClientRect().top + place.clientHeight / 2;
  return Math.max(0, pages.filter((one) => one.getBoundingClientRect().top <= middle).length - 1);
}

export function PdfStage({ t, file }: { t: Words; file: ShownFile }) {
  const [pages, setPages] = useState<Pages | null>(null);
  const [failed, setFailed] = useState(false);
  // Why it has no pages where it is another organization's file kept from here for an address read on the way.
  const [why, setWhy] = useState("");
  const [at, setAt] = useState(0);
  const stage = useRef<HTMLDivElement>(null);
  const small = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let live = true;
    setPages(null);
    setFailed(false);
    setWhy("");
    setAt(0);
    void callMethod("files.info", { file: file.id, pages: "true" }).then((answer) => {
      if (!live) return;
      const sizes = answer.ok ? (answer.file as { page_sizes?: Pages }).page_sizes : undefined;
      if (sizes?.length) return setPages(sizes);
      setFailed(true);
      void whyFileWontOpen(file.url).then((said) => live && setWhy(said));
    });
    return () => void (live = false);
    // Read once for the file; its address changing anew asks nothing again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [file.id]);
  // The small page of the one read stays in sight.
  useEffect(() => small.current?.children[at]?.scrollIntoView({ block: "nearest" }), [at]);
  if (!pages) {
    return (
      <div className="m-viewer-stage m-document-stage" data-paper="">
        {why ? <ShareWhy t={t} why={why} className="m-document-note" /> : <p className="m-document-note" role="status">{t(failed ? "filePreviewFailed" : "loadingWord")}</p>}
      </div>
    );
  }
  return (
    <div className="m-viewer-stage m-pdf-stage" data-paper="">
      <div className="m-pdf-small" ref={small}>
        {pages.map(([across, down], page) => (
          <button key={page} type="button" aria-label={t("pageNumber", { page: page + 1 })} aria-current={page === at}
            onClick={() => stage.current?.children[page]?.scrollIntoView({ block: "start" })}>
            <img src={pageAddress(file.url, page, SMALL_WIDTH)} alt="" loading="lazy" style={{ aspectRatio: `${across} / ${down}` }} />
            <span>{page + 1}</span>
          </button>
        ))}
      </div>
      <div className="m-pdf-pages" ref={stage} onScroll={(event) => setAt(pageAt(event.currentTarget, [...event.currentTarget.children]))}>
        {pages.map(([across, down], page) => (
          <img key={page} className="m-document-page" src={pageAddress(file.url, page, 1000)} alt="" loading={page < 2 ? "eager" : "lazy"} style={{ aspectRatio: `${across} / ${down}` }} />
        ))}
      </div>
    </div>
  );
}

export function OfficeStage({ t, language, file }: { t: Words; language: string; file: ShownFile }) {
  const reading = officeReadingOf(file.name, file.mimetype)!;
  const sheet = reading.kind === "xlsx";
  const [zoom, setZoom] = useState(100);
  const [drawn, setDrawn] = useState<"reading" | "drawn" | "failed">("reading");
  const [why, setWhy] = useState("");
  const [page, setPage] = useState({ at: 1, of: 0 });
  const stage = useRef<HTMLDivElement>(null);
  const root = useRef<HTMLDivElement>(null);
  const tabs = useRef<HTMLElement>(null);
  const look = () => {
    const pages = [...(root.current?.querySelectorAll("section.docx, [data-slide-index], .hwp-page") ?? [])];
    const next = { at: stage.current ? pageAt(stage.current, pages) + 1 : 1, of: pages.length };
    setPage((now) => (now.at === next.at && now.of === next.of ? now : next));
  };
  useEffect(() => {
    let live = true;
    let letGo: (() => void) | null = null;
    const at = root.current!;
    const bar = tabs.current!;
    setDrawn("reading");
    setWhy("");
    setPage({ at: 1, of: 0 });
    (async () => {
      // One too large to draw whole in the page is not read at all: its view offers the download.
      if (file.size > OFFICE_DRAWN_MOST) throw new Error("file: too large to draw");
      const answer = await fetch(file.url, { credentials: "same-origin" });
      if (!answer.ok) {
        const said = await plainRefusalOf(answer);
        if (live) setWhy(said);
        throw new Error(`file: ${answer.status}`);
      }
      const bytes = new Uint8Array(await answer.arrayBuffer());
      if (!live) return;
      const done = await drawOfficeFile(reading, bytes, file.name, language, at, bar);
      if (!live) return done?.();
      letGo = done;
      setDrawn(done ? "drawn" : "failed");
      look();
    })().catch(() => live && setDrawn("failed"));
    return () => {
      live = false;
      letGo?.();
      at.replaceChildren();
      bar.replaceChildren();
    };
    // One drawing for the file; its address changing anew draws nothing again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [file.id]);
  // The drawing fits its pages to its width as it changes.
  useEffect(() => void window.dispatchEvent(new Event("resize")), [zoom]);
  const step = (by: number) => setZoom((now) => ZOOMS[Math.max(0, Math.min(ZOOMS.length - 1, ZOOMS.indexOf(now) + by))] ?? now);
  return (
    <>
      <div className="m-viewer-stage m-document-stage" ref={stage} data-sheet="" onScroll={look}>
        <div className={sheet ? "m-document m-document-sheet" : "m-document"} style={sheet ? undefined : { width: (PAGE_WIDTH * zoom) / 100 }}>
          {drawn === "failed" && why ? <ShareWhy t={t} why={why} className="m-document-note" />
            : drawn !== "drawn" && <p className="m-document-note" role="status">{t(drawn === "failed" ? "filePreviewFailed" : "loadingWord")}</p>}
          <div className="light" ref={root} style={sheet ? { zoom: zoom / 100 } : undefined} />
          <nav className="sheets" ref={tabs} hidden={!sheet} />
        </div>
      </div>
      <div className="m-document-zoom">
        <button type="button" aria-label={t("zoomOut")} title={t("zoomOut")} disabled={zoom === ZOOMS[0]} onClick={() => step(-1)}>−</button>
        <select aria-label={t("zoom")} value={zoom} onChange={(event) => setZoom(Number(event.target.value))}>
          {ZOOMS.map((size) => <option key={size} value={size}>{size}%</option>)}
        </select>
        <button type="button" aria-label={t("zoomIn")} title={t("zoomIn")} disabled={zoom === ZOOMS.at(-1)} onClick={() => step(1)}>+</button>
      </div>
      {drawn === "drawn" && page.of > 0 && <div className="m-document-at">{t("pageOf", { at: page.at, of: page.of })}</div>}
    </>
  );
}
