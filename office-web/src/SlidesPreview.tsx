// A presentation's File › Print preview, as the original's: a bar over the
// file in place of its toolbar — Close preview, the layout (a slide a page,
// with or without its notes, or handouts of one to nine slides a page), the
// handouts' orientation, Hide background, Include skipped slides, Download as
// PDF and Print — and the pages as they will print, drawn from the engine's
// own print of the deck, with the page shown and the zoom at their foot.
import { useCallback, useEffect, useRef, useState } from "react";
import { ArrowLeftIcon, DownloadIcon, PrintIcon, SearchIcon, ZoomInIcon, ZoomOutIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "./i18n";
import { printPdf } from "./printPdf";
import { drawPage, readPdf, type Drawable } from "./printPages";
import "./slides-preview.css";

export type Printed = { layout: "slides" | "notes" | "handouts"; perPage?: number; orientation?: "portrait" | "landscape"; includeHidden: boolean };
const layouts: [string, MessageKey, Omit<Printed, "includeHidden" | "orientation">][] = [
  ["slides", "preview.slide", { layout: "slides" }], ["notes", "preview.slideNotes", { layout: "notes" }],
  ...[1, 2, 3, 4, 6, 9].map((n): [string, MessageKey, Omit<Printed, "includeHidden" | "orientation">] => [`handouts${n}`, "preview.handouts", { layout: "handouts", perPage: n }]),
];

export function SlidesPreview({ make, give, onClose }: {
  /** The engine's print of the deck as a PDF. */
  make: (printed: Printed) => Promise<Uint8Array>;
  /** Hands the person a PDF to keep. */
  give: (bytes: Uint8Array) => void;
  onClose: () => void;
}) {
  const [layout, setLayout] = useState("slides");
  // The handouts landscape at first, as the original's.
  const [orientation, setOrientation] = useState<"portrait" | "landscape">("landscape");
  const [hidden, setHidden] = useState(true);
  const [made, setMade] = useState<{ bytes: Uint8Array; pdf: Drawable } | null>(null);
  const [shown, setShown] = useState(1);
  const [zoom, setZoom] = useState(1);
  // The middle of the zoom's buttons fits the pages to the width of the window, and pressed again lets them be as they were.
  const [fit, setFit] = useState(false);
  const pages = useRef<HTMLDivElement>(null);
  const chosen = layouts.find(([key]) => key === layout)![2];
  const printed: Printed = { ...chosen, includeHidden: hidden, ...(chosen.layout === "slides" ? {} : { orientation }) };
  const asked = JSON.stringify(printed);
  useEffect(() => {
    let live = true;
    void make(JSON.parse(asked) as Printed).then(async (bytes) => {
      const pdf = await readPdf(bytes);
      if (live) setMade({ bytes, pdf });
      else void pdf.loadingTask.destroy();
    }, () => undefined);
    return () => {
      live = false;
    };
  }, [asked, make]);
  useEffect(() => () => void made?.pdf.loadingTask.destroy(), [made]);
  // The pages drawn as they are made, and again at another zoom.
  useEffect(() => {
    if (!made) return;
    for (const [at, canvas] of [...(pages.current?.querySelectorAll("canvas") ?? [])].entries()) void drawPage(made.pdf, at + 1, canvas).catch(() => undefined);
  }, [made, zoom, fit]);
  const scrolled = useCallback(() => {
    const box = pages.current;
    if (!box) return;
    const middle = box.getBoundingClientRect().top + box.clientHeight / 2;
    const at = [...box.querySelectorAll("canvas")].findIndex((canvas) => canvas.getBoundingClientRect().bottom >= middle);
    setShown(at < 0 ? box.querySelectorAll("canvas").length : at + 1);
  }, []);
  const top = document.querySelector(".tool-bar")?.getBoundingClientRect().top ?? 56;
  return (
    <div className="slides-preview" role="dialog" aria-label={t("preview.title")} style={{ insetBlockStart: top }}
      onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
      <div className="slides-preview-bar">
        <button type="button" className="pill text" onClick={onClose}><ArrowLeftIcon size={20} />{t("preview.close")}</button>
        <select aria-label={t("preview.layout")} value={layout} onChange={(event) => setLayout(event.target.value)}>
          {layouts.map(([key, label, { perPage }]) => <option key={key} value={key}>{t(label, { n: perPage ?? 1 })}</option>)}
        </select>
        <select aria-label={t("preview.orientation")} value={orientation} disabled={chosen.layout === "slides"}
          onChange={(event) => setOrientation(event.target.value as "portrait" | "landscape")}>
          <option value="portrait">{t("preview.portrait")}</option>
          <option value="landscape">{t("preview.landscape")}</option>
        </select>
        {/* The engine prints a slide with its background; leaving it out is the original's alone yet. */}
        <button type="button" className="pill text" aria-pressed={false} disabled>{t("preview.hideBackground")}</button>
        <button type="button" className="pill text" aria-pressed={hidden} onClick={() => setHidden(!hidden)}>{t("preview.skipped")}</button>
        <span className="slides-preview-gap" />
        <button type="button" className="pill text" disabled={!made} onClick={() => made && give(made.bytes)}><DownloadIcon size={20} />{t("preview.pdf")}</button>
        <button type="button" className="pill text" disabled={!made} onClick={() => made && printPdf(made.bytes)}><PrintIcon size={20} />{t("preview.print")}</button>
      </div>
      <div className={`slides-preview-pages${fit ? " fit" : ""}`} ref={pages} onScroll={scrolled} style={{ ["--zoom" as string]: zoom }}>
        {made && Array.from({ length: made.pdf.numPages }, (_, at) => <canvas key={`${asked}.${at}`} aria-label={t("preview.page", { n: at + 1 })} />)}
      </div>
      <div className="slides-preview-foot">
        <span>{shown}</span><span>/</span><span>{made?.pdf.numPages ?? "…"}</span><span>{t("preview.pages")}</span>
        <button type="button" className="round small" aria-label={t("view.zoomOut")} onClick={() => (setFit(false), setZoom((now) => Math.max(0.5, now - 0.25)))}><ZoomOutIcon size={20} /></button>
        <button type="button" className="round small" aria-label={t("view.fit")} title={t("view.fit")} aria-pressed={fit} onClick={() => setFit(!fit)}><SearchIcon size={20} /></button>
        <button type="button" className="round small" aria-label={t("view.zoomIn")} onClick={() => (setFit(false), setZoom((now) => Math.min(2, now + 0.25)))}><ZoomInIcon size={20} /></button>
      </div>
    </div>
  );
}
