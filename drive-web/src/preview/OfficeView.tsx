// A Word, Excel, PowerPoint or Hangul file drawn to read with the office's
// one reading module, its pages as wide as a PDF's.
import { useEffect, useRef, useState } from "react";
import { api } from "../api";
import { drawHangul, drawLight, editorKind } from "../files/editors";
import { PAGE_WIDTH } from "./kinds";
import { failureOf, type ViewerProps } from "./viewer";
import { Waiting } from "./Waiting";

/** What each kind's drawing calls a page: Word's, PowerPoint's, Hangul's. */
const PAGES = "section.docx, .hwp-page, [data-slide-index]";

/** Names each Word page's size on it and answers how each is printed: on a sheet of that size. */
function papersOf(root: HTMLElement): string {
  const sizes: string[] = [];
  for (const page of root.querySelectorAll<HTMLElement>("section.docx")) {
    const { width, minHeight } = page.style;
    if (!width || !minHeight) continue;
    const size = `${width} ${minHeight}`;
    if (!sizes.includes(size)) sizes.push(size);
    page.dataset.paper = String(sizes.indexOf(size));
  }
  return sizes.map((size, at) => `@page word-${at} { size: ${size}; margin: 0; } .pv-office [data-paper="${at}"] { page: word-${at}; }`).join("\n");
}

export function OfficeView({ file, zoom, onDrawn, onFailed }: ViewerProps) {
  const root = useRef<HTMLDivElement>(null);
  const tabs = useRef<HTMLElement>(null);
  const tell = useRef({ onDrawn, onFailed });
  tell.current = { onDrawn, onFailed };
  const kind = editorKind(file.mimeType);
  const sheet = kind === "spreadsheets";
  // Until the file is read and its drawing begun — its engine fetched the
  // first time, a Hangul file's for seconds — the stage says it is loading,
  // as it does for the other kinds, rather than lying empty.
  const drawing = `${file.id} ${file.headRevisionId ?? ""} ${kind}`;
  const [drawnOf, setDrawnOf] = useState("");
  const [papers, setPapers] = useState("");
  useEffect(() => {
    const at = root.current;
    const bar = tabs.current;
    if (!at || !bar) return;
    let live = true;
    const mark = () => {
      const pages = [...at.querySelectorAll<HTMLElement>(PAGES)].filter((page) => !page.parentElement?.closest(PAGES));
      pages.forEach((page, index) => (page.dataset.page = page.dataset.slideIndex ?? String(index)));
      setPapers(papersOf(at));
      // The first page or sheet drawn takes the loading words' place at once.
      if (pages.length || at.querySelector("canvas, table")) setDrawnOf(drawing);
      tell.current.onDrawn();
    };
    (async () => {
      const bytes = new Uint8Array(await (await api.content(file.id)).arrayBuffer());
      if (!live) return;
      const drawn = kind === "hwp" ? await drawHangul(bytes, at) : await drawLight(file, bytes, at, bar);
      if (!live) return;
      if (!drawn) return tell.current.onFailed();
      setDrawnOf(drawing);
      mark();
    })().catch((error: unknown) => live && tell.current.onFailed(failureOf(error)));
    const grown = new MutationObserver(() => live && mark());
    grown.observe(at, { childList: true, subtree: true });
    return () => {
      live = false;
      grown.disconnect();
      at.replaceChildren();
      bar.replaceChildren();
    };
  }, [file.id, file.headRevisionId, kind, drawing]);
  useEffect(() => {
    // The drawing fits its pages to its width as the window changes.
    window.dispatchEvent(new Event("resize"));
    tell.current.onDrawn();
  }, [zoom]);
  const width = (PAGE_WIDTH * zoom) / 100;
  return (
    <div className={sheet ? "pv-sheet" : "pv-office"} style={sheet ? undefined : { width }}>
      {drawnOf !== drawing && <Waiting />}
      {papers && <style>{papers}</style>}
      <div className="light" ref={root} data-extent="used" data-fit="each" style={sheet ? { zoom: zoom / 100 } : undefined} />
      <nav className="sheets" ref={tabs} hidden={!sheet} />
    </div>
  );
}
