// A PDF's pages one under another, each drawn as it comes near, its words
// over it to pick and find, its links to follow.
import { useEffect, useRef, useState } from "react";
import { api } from "../api";
import { pictureOfPreview } from "../files/pictures";
import { t } from "../i18n";
import { PAGE_WIDTH } from "./kinds";
import { drawPage, openPdf, pdfJs, type PdfDocument, type PdfPage } from "./pdf";
import { onlySeen, openSeen } from "./seen";
import { pickWords } from "./selecting";
import { failureOf, type ViewerProps } from "./viewer";
import { Waiting } from "./Waiting";

const NEAR = "1200px 0px";

export function PdfView({ file, zoom, onDrawn, onFailed, onDocument }: ViewerProps & { onDocument: (document: PdfDocument | null) => void }) {
  const [pdf, setPdf] = useState<PdfDocument | null>(null);
  const [sizes, setSizes] = useState<{ width: number; height: number }[]>([]);
  const [password, setPassword] = useState<{ wrong: boolean; give: (text: string) => void } | null>(null);
  // A workbook's sheet shown, where its pages are its sheets' (seen.ts).
  const [sheet, setSheet] = useState(0);
  const tell = useRef({ onDrawn, onFailed, onDocument });
  tell.current = { onDrawn, onFailed, onDocument };
  useEffect(() => {
    let live = true;
    let close = () => undefined as void;
    (async () => {
      const url = onlySeen(file) ? null : await api.contentLink(file.id);
      if (!live) return;
      const opened = url === null ? await openSeen(file) : await openPdf({ url: new URL(url, window.location.origin).href }, (wrong) =>
        new Promise<string>((give) => live && setPassword({ wrong, give: (text) => (setPassword(null), give(text)) })));
      if (!live) return opened.close();
      close = opened.close;
      const first = (await opened.document.getPage(1)).getViewport({ scale: 1 });
      if (!live) return;
      // Pages are taken to be the first's size until each is drawn.
      setSizes(Array.from({ length: opened.document.numPages }, () => ({ width: first.width, height: first.height })));
      setSheet(Math.max(0, opened.document.sheets?.findIndex((one) => one.active) ?? 0));
      setPdf(opened.document);
      tell.current.onDocument(opened.document);
      pictureOfPreview(file, { pdf: opened.document });
    })().catch((error: unknown) => live && tell.current.onFailed(failureOf(error)));
    return () => {
      live = false;
      close();
      tell.current.onDocument(null);
    };
  }, [file.id, file.headRevisionId]);
  useEffect(() => {
    if (pdf) tell.current.onDrawn();
  }, [pdf, zoom, sizes]);
  if (password) return <PasswordAsked wrong={password.wrong} onGive={password.give} />;
  if (!pdf) return <Waiting />;
  const width = (PAGE_WIDTH * zoom) / 100;
  const sheets = pdf.sheets ?? [];
  const shownSheet = sheets[sheet];
  // A sheet's pages alone, one under another; every page where there are no sheets.
  const shownPages = sizes.map((size, index) => ({ size, index }))
    .filter(({ index }) => !shownSheet || (index >= shownSheet.firstPage - 1 && index < shownSheet.firstPage - 1 + shownSheet.pages));
  // What the drawn pages leave out is said above them: a workbook's sheets past those drawn, a sheet's rows and columns,
  // a document's pages.
  const sheetsCut = shownSheet && pdf.cut?.sheets
    ? t("preview.sheetsCut", { total: pdf.cut.sheets.toLocaleString(), count: sheets.length.toLocaleString() }) : "";
  const cut = shownSheet?.cut
    ? t("preview.sheetCut", { rows: shownSheet.cut.rows.toLocaleString(), columns: shownSheet.cut.columns.toLocaleString() })
    : !shownSheet && pdf.cut?.pages ? t("preview.pagesCut", { total: pdf.cut.pages.toLocaleString(), count: sizes.length.toLocaleString() }) : "";
  return (
    <div className="pv-pages">
      {sheetsCut && <p className="pv-cut pv-pages-cut">{sheetsCut}</p>}
      {cut && <p className="pv-cut pv-pages-cut">{cut}</p>}
      {shownPages.map(({ size, index }) => (
        <Page
          key={index}
          pdf={pdf}
          index={index}
          width={width}
          height={(width * size.height) / size.width}
          onSize={(found) =>
            setSizes((all) => (all[index].width === found.width && all[index].height === found.height ? all : all.map((one, at) => (at === index ? found : one))))
          }
        />
      ))}
      {sheets.length > 0 && (
        <div className="pv-sheet-tabs" role="tablist" aria-label={t("preview.sheets")}>
          {sheets.map((one, at) => (
            <button key={at} role="tab" className={at === sheet ? "on" : ""} aria-selected={at === sheet} onClick={() => setSheet(at)}>
              {one.name}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

function PasswordAsked({ wrong, onGive }: { wrong: boolean; onGive: (text: string) => void }) {
  const [text, setText] = useState("");
  return (
    <form className="pv-card" onSubmit={(event) => (event.preventDefault(), text && onGive(text))}>
      <h2>{t("preview.passwordTitle")}</h2>
      <p>{t(wrong ? "preview.passwordWrong" : "preview.passwordBody")}</p>
      <input className="text-field" type="password" autoComplete="off" autoFocus aria-label={t("preview.password")} placeholder={t("preview.password")} value={text} onChange={(event) => setText(event.target.value)} />
      <button className="pill-button primary" disabled={!text}>
        {t("dialog.ok")}
      </button>
    </form>
  );
}

function Page({ pdf, index, width, height, onSize }: { pdf: PdfDocument; index: number; width: number; height: number; onSize: (size: { width: number; height: number }) => void }) {
  const box = useRef<HTMLDivElement>(null);
  const [near, setNear] = useState(false);
  const size = useRef(onSize);
  size.current = onSize;
  useEffect(() => {
    const watch = new IntersectionObserver((entries) => setNear(entries[entries.length - 1].isIntersecting), { rootMargin: NEAR });
    if (box.current) watch.observe(box.current);
    return () => watch.disconnect();
  }, []);
  useEffect(() => {
    const holder = box.current;
    if (!near || !holder) return;
    let live = true;
    let drawn: PdfPage | null = null;
    let letGo: (() => void) | null = null;
    void (async () => {
      const page = await pdf.getPage(index + 1);
      if (!live) return;
      drawn = page;
      const whole = page.getViewport({ scale: 1 });
      size.current({ width: whole.width, height: whole.height });
      const canvas = document.createElement("canvas");
      const viewport = await drawPage(page, canvas, width);
      if (!live) return;
      const words = document.createElement("div");
      words.className = "pv-words";
      words.style.setProperty("--total-scale-factor", String(viewport.scale));
      const links = document.createElement("div");
      links.className = "pv-links";
      holder.replaceChildren(canvas, words, links);
      const { TextLayer } = await pdfJs();
      await new TextLayer({ textContentSource: page.streamTextContent(), container: words, viewport }).render();
      if (!live) return;
      letGo = pickWords(words);
      holder.dataset.drawn = "1";
      holder.dispatchEvent(new CustomEvent("drawn"));
      for (const note of await page.getAnnotations()) {
        if (!live) return;
        if (note.subtype !== "Link" || (!note.dest && !/^(https?:|mailto:)/iu.test(note.url ?? ""))) continue;
        const [x1, y1, x2, y2] = viewport.convertToViewportRectangle(note.rect);
        const link = document.createElement("a");
        Object.assign(link.style, { left: `${Math.min(x1, x2)}px`, top: `${Math.min(y1, y2)}px`, width: `${Math.abs(x2 - x1)}px`, height: `${Math.abs(y2 - y1)}px` });
        if (note.url) {
          link.href = note.url;
          link.target = "_blank";
          link.rel = "noopener noreferrer";
          link.title = note.url;
        } else {
          link.href = "#";
          link.onclick = (event) => {
            event.preventDefault();
            void goTo(pdf, note.dest, holder);
          };
        }
        links.append(link);
      }
    })().catch(() => undefined);
    return () => {
      live = false;
      letGo?.();
      delete holder.dataset.drawn;
      holder.replaceChildren();
      drawn?.cleanup();
    };
  }, [near, pdf, index, width]);
  return <div ref={box} className="pv-page" data-page={index} style={{ width, height }} />;
}

/** Follows a link within the PDF to its page. */
async function goTo(pdf: PdfDocument, named: unknown, from: HTMLElement): Promise<void> {
  const place = typeof named === "string" ? await pdf.getDestination(named) : named;
  if (!Array.isArray(place)) return;
  const page = typeof place[0] === "number" ? place[0] : await pdf.getPageIndex(place[0]);
  from.parentElement?.querySelector(`[data-page="${page}"]`)?.scrollIntoView();
}

/** The pages small, beside them: the one read marked, a press goes to it. */
export function PdfThumbs({ pdf, at, onGo }: { pdf: PdfDocument; at: number; onGo: (page: number) => void }) {
  const list = useRef<HTMLOListElement>(null);
  useEffect(() => {
    list.current?.children[at]?.scrollIntoView({ block: "nearest" });
  }, [at]);
  return (
    <ol className="pv-thumbs" ref={list} aria-label={t("preview.thumbnails")}>
      {Array.from({ length: pdf.numPages }, (_, index) => (
        <li key={index}>
          <span aria-hidden>{index + 1}</span>
          <button className={at === index ? "on" : ""} aria-label={t("preview.pageNumber", { n: index + 1 })} aria-current={at === index || undefined} onClick={() => onGo(index)}>
            <Thumb pdf={pdf} index={index} />
          </button>
        </li>
      ))}
    </ol>
  );
}

const THUMB_WIDTH = 72;

function Thumb({ pdf, index }: { pdf: PdfDocument; index: number }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const target = canvas.current;
    if (!target) return;
    const watch = new IntersectionObserver((entries) => {
      if (!entries.some((entry) => entry.isIntersecting)) return;
      watch.disconnect();
      pdf.getPage(index + 1).then((page) => drawPage(page, target, THUMB_WIDTH)).catch(() => undefined);
    }, { rootMargin: "400px 0px" });
    watch.observe(target);
    return () => watch.disconnect();
  }, [pdf, index]);
  return <canvas ref={canvas} aria-hidden />;
}
