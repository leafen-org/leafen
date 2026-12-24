// A file read with no sign-in: drawn as the preview draws its kind, with its
// pages, its size, finding in it, printing and downloading it, its comments
// beside it to read, as anyone who may view it may read them, its head's menus
// and the head hidden on asking. One its owner keeps from being downloaded
// isn't shown here, as it is shown only to those who sign in.
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";
import { linkTo, type DriveFile } from "../api";
import { useAskedFirst } from "../files/risky";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { CommentCards, SIDE } from "../preview/CommentCards";
import { askedTime, useFilmSide, type FilmPart } from "../preview/FilmSide";
import { FindBar } from "../preview/FindBar";
import { MenuBar, ToolRow, type HeadMenu } from "../preview/Head";
import { commentsLine } from "../preview/menus";
import { ImageView } from "../preview/ImageView";
import { drawnByOffice, fillsStage, findStarts, fitOf, gutterOf, nextZoom, startsFitted, thumbsFit, THUMBS_WIDTH, toolsOf, useShownAs, type Shown } from "../preview/kinds";
import { MediaView, playKey } from "../preview/MediaView";
import { Notes, useHeld } from "../preview/Notes";
import { OfficeView } from "../preview/OfficeView";
import type { PdfDocument } from "../preview/pdf";
import { PdfThumbs, PdfView } from "../preview/PdfView";
import { printFile } from "../preview/print";
import { PreviewShortcuts } from "../preview/PreviewShortcuts";
import { TextView } from "../preview/TextView";
import { useCommenting } from "../preview/useCommenting";
import { usePages } from "../preview/usePages";
import type { Failure } from "../preview/viewer";
import "../preview/styles";
import { saidOf } from "../refusals";
import { mac } from "../shell/keys";
import { useTabTitle } from "../shell/tabTitle";
import { SignInButton } from "./LinkPage";
import { saveLinked } from "./linkApi";
import { linkMenus } from "./linkMenus";
import { LinkReport } from "./LinkReport";

/** How a file is shown here: what is in an archive is read for those who sign in. */
const shownHere = (shown: Shown): Shown => (shown === "archive" ? "none" : shown);

export function LinkFile({ file, onClose, previous, next, stepped = false }: {
  file: DriveFile; /** Gone on to from the item beside it: a film or a sound waits to be played. */ stepped?: boolean;
  /** Closes the file over the folder it was opened from; none for one at its own address. */
  onClose?: () => void; previous?: (() => void) | null; next?: (() => void) | null;
}) {
  const [failed, setFailed] = useState<Failure | null>(null);
  const [said, setSaid] = useState("");
  const [natural, setNatural] = useState<{ width: number; height: number } | null>(null);
  const [zoom, setZoom] = useState(100);
  const [pdf, setPdf] = useState<PdfDocument | null>(null);
  const [find, setFind] = useState(false);
  const [findAsk, setFindAsk] = useState<{ by: 1 | -1; times: number }>({ by: 1, times: 0 });
  const [full, setFull] = useState(false);
  const [openMenu, setOpenMenu] = useState<HeadMenu | null>(null);
  const [thumbsAsked, setThumbsShown] = useState<boolean | null>(null);
  // The pane at the pages' side put away whole by its foot button, as the preview's (PdfView.tsx PdfThumbs).
  const [paneAway, setPaneAway] = useState(false);
  const [headHidden, setHeadHidden] = useState(false);
  const [keysShown, setKeysShown] = useState(false);
  const [reporting, setReporting] = useState(false);
  const [drawn, setDrawn] = useState(0);
  const [part, setPart] = useState<FilmPart | null>(null);
  const [room, setRoom] = useState({ stage: 1024, width: 800, height: 500 });
  const root = useRef<HTMLDivElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  const doc = useRef<HTMLDivElement>(null);
  useTabTitle(onClose ? undefined : file.name);
  const mayDownload = file.capabilities?.canDownload === true;
  const as = useShownAs(file);
  const shown = mayDownload ? shownHere(as) : "none";
  // A link shut since the file was opened, or the file gone, leaves nothing to download: signing in is the way on.
  const mayTake = mayDownload && !failed?.shut;
  const broken = failed !== null || shown === "none";
  const little = shown === "image" && (!natural || (natural.width <= (room.width - 16) / 2 && natural.height <= room.height / 2));
  const { onHeld, said: heldSaid, less } = useHeld(file.id);
  const tools = less({ ...toolsOf(broken ? "none" : shown), details: false, ...(little ? { zoom: null } : {}) });
  const { pages, goPage } = usePages({ doc, stage, drawn, on: tools.pages, count: pdf?.numPages, id: file.id });
  const talk = useCommenting({ file, doc, select: tools.select, pages: pages?.count ?? 1, drawn, zoom, room, off: broken, timed: shown === "video" });
  const side = talk.beside ? SIDE : 0;
  // What was done, over the page's foot for a moment, as those signed in are told it.
  const [done, setDone] = useState("");
  useEffect(() => {
    const timer = done ? window.setTimeout(() => setDone(""), 5000) : 0;
    return () => window.clearTimeout(timer);
  }, [done]);
  const film = useFilmSide({ file, on: shown === "video" && !broken, part, onPart: setPart, say: setDone, link: () => linkTo(`/drive/file/d/${file.id}/view`) });

  useEffect(() => {
    (stage.current ?? root.current)?.focus({ preventScroll: true });
    const follow = () => setFull(document.fullscreenElement !== null);
    document.addEventListener("fullscreenchange", follow);
    return () => document.removeEventListener("fullscreenchange", follow);
  }, []);
  useLayoutEffect(() => {
    const box = stage.current;
    if (!box) return;
    const read = () => setRoom({ stage: box.offsetWidth, width: Math.max(200, box.clientWidth - gutterOf(shown)), height: Math.max(150, box.clientHeight - 80) });
    read();
    const watch = new ResizeObserver(read);
    watch.observe(box);
    return () => watch.disconnect();
  }, [shown]);
  const onDrawn = useCallback(() => setDrawn((times) => times + 1), []);
  const onFailed = useCallback((failure?: Failure) => setFailed(failure ?? {}), []);
  const stepZoom = (by: 1 | -1) => setZoom((now) => nextZoom(now, by, shown === "image"));
  const fitAt = useRef(0);
  // As the stage is now, its scroll bar's place kept: the room read last may be from before the file came.
  const fitZoom = () => setZoom((fitAt.current = fitOf(stage.current ? Math.max(200, stage.current.clientWidth - gutterOf(shown)) : room.width)));
  // Where a page is wider than the window, it starts as wide as the window (kinds.ts).
  const tight = startsFitted(shown, tools, room.stage, room.width);
  useEffect(() => {
    if (tight) fitZoom();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tight]);
  const fullScreen = () => void (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen?.());
  const [asking, askFirst] = useAskedFirst();
  const download = () => mayTake && askFirst([file], () => void saveLinked([file], () => false, setSaid));
  const print = () => mayTake && tools.print === true && void printFile(file, shown).catch((error: unknown) => setSaid(saidOf(error)));

  const keys = (event: KeyboardEvent) => {
    const target = event.target instanceof HTMLElement ? event.target : null;
    if (keysShown || reporting || asking || document.querySelector(".menu-layer") || target?.closest("input:not([type=range]), textarea, select")) return;
    const command = (mac ? event.metaKey : event.ctrlKey) && !event.altKey;
    const act = (run: () => void) => {
      event.preventDefault();
      event.stopImmediatePropagation();
      run();
    };
    if (command) {
      if (event.code === "KeyP" && tools.print) act(print);
      else if (event.code === "KeyD" && mayTake) act(download);
      else if (event.code === "Slash") act(() => setKeysShown(true));
      else if (event.code === "KeyF" && tools.find) act(() => setFind(true));
      else if (event.code === "KeyG" && tools.find) act(() => (find ? setFindAsk((was) => ({ by: event.shiftKey ? -1 : 1, times: was.times + 1 })) : setFind(true)));
      return;
    }
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    if ((shown === "video" || shown === "audio") && playKey(event)) return act(() => undefined);
    if (event.key === "Escape" && film.pane) act(() => setPart(null));
    else if (event.key === "Escape" && talk.active) act(() => talk.setActive(null));
    else if (event.key === "Escape" && (find || onClose)) act(() => (find ? setFind(false) : onClose?.()));
    else if (event.key === backKey() && previous && !target?.matches("input")) act(previous);
    else if (event.key === aheadKey() && next && !target?.matches("input")) act(next);
    else if ((event.key === "+" || event.key === "=") && tools.zoom) act(() => stepZoom(1));
    else if (event.key === "-" && tools.zoom) act(() => stepZoom(-1));
  };
  const latestKeys = useRef(keys);
  latestKeys.current = keys;
  useEffect(() => {
    const listen = (event: KeyboardEvent) => latestKeys.current(event);
    window.addEventListener("keydown", listen, true);
    return () => window.removeEventListener("keydown", listen, true);
  }, []);

  const viewer = { file, zoom, onDrawn, onFailed, onHeld };
  const thumbsShown = thumbsAsked ?? thumbsFit(room.width, side);
  const thumbs = pdf !== null && !broken && !paneAway && thumbsShown;
  const menus = linkMenus({
    tools, mayDownload: mayTake, zoom, download, print, stepZoom, resetZoom: () => setZoom(100), fullScreen, find: () => setFind(true), shortcuts: () => setKeysShown(true),
    report: () => setReporting(true),
    thumbnails: pdf !== null && !broken ? { label: t("preview.thumbnails"), checked: thumbsShown, onSelect: () => setThumbsShown(!thumbsShown) } : null,
    film: film.items, comments: broken ? null : commentsLine(talk),
  });
  return (
    <>
    <div
      className={`preview link-file${onClose ? "" : " alone"}${headHidden || full ? " bare" : ""}${full ? " full" : ""}${film.pane ? " with-details" : ""}`}
      role={onClose ? "dialog" : "main"} aria-modal={onClose ? true : undefined} aria-label={file.name} tabIndex={-1} ref={root}
    >
      <div className="pv-head">
        {onClose && (
          <button className="icon-button small on-dark" aria-label={t("preview.close")} title={t("preview.close")} onClick={onClose}>
            <Icon name="close" size={20} />
          </button>
        )}
        <span className="pv-kind"><KindIcon kind={shownKind(file)} size={24} /></span>
        <div className="pv-title">
          <div className="pv-name-row"><h1 className="link-name" title={file.name}>{file.name}</h1></div>
          <MenuBar menus={menus} openMenu={openMenu} setOpenMenu={setOpenMenu} />
        </div>
        <span className="grow" />
        <SignInButton />
      </div>
      <ToolRow tools={tools} zoom={zoom} setZoom={setZoom} stepZoom={stepZoom} fitZoom={fitZoom} fitted={tight && zoom === fitAt.current} pages={pages} onGo={goPage}
        onDownload={download} mayDownload={mayTake} onPrint={print} onFull={fullScreen} onDetails={() => undefined} commenting={false} film={film.tools} moreItems={film.items}
        onHide={() => setHeadHidden(!headHidden)} hidden={headHidden} />
      {said && <p className="pv-risk" role="alert"><Icon name="warning" size={18} /> {t("toast.failed", { message: said })}</p>}
      <Notes risk={null} held={heldSaid} />
      {find && tools.find && <FindBar doc={() => doc.current} pdf={pdf} drawn={drawn} starts={findStarts(shown)} ask={findAsk} onClose={() => setFind(false)} />}
      <div className="pv-body">
        {pdf && !broken && <PdfThumbs pdf={pdf} at={pages?.at ?? 0} onGo={goPage} shown={thumbs} onShow={setThumbsShown} pane={!paneAway} onPane={(on) => setPaneAway(!on)} />}
        <div className={`pv-stage${shown === "pdf" ? " paged" : ""}${fillsStage(shown) && !broken ? " filled" : ""}${zoom > 100 && shown === "image" ? " movable" : ""}`} ref={stage} tabIndex={-1} role="region" aria-label={t("preview.showing", { name: file.name })}>
          <div className={`pv-ground${shown === "table" && !broken ? " left" : ""}`} style={{ ["--side" as string]: `${side}px`, ["--start" as string]: thumbs ? `${THUMBS_WIDTH}px` : "0px" }}>
            <div className="pv-doc" ref={doc}>
              {broken && (
                <div className="pv-card">
                  <h2>{t(failed?.message ? "preview.failedTitle" : "preview.noPreview")}</h2>
                  {(failed?.message || !mayDownload) && <p>{failed?.message ?? t("link.notToDownload")}</p>}
                  <div className="pv-card-actions">
                    {mayTake ? (
                      <button className="pill-button primary" onClick={download}>
                        <Icon name="download" size={18} /> {t("preview.download")}
                      </button>
                    ) : <SignInButton />}
                  </div>
                </div>
              )}
              {!broken && shown === "image" && <ImageView {...viewer} onNatural={setNatural} room={{ width: room.width - 16 - side, height: room.height }} />}
              {!broken && shown === "pdf" && <PdfView {...viewer} onDocument={setPdf} />}
              {!broken && drawnByOffice(shown) && <OfficeView {...viewer} />}
              {!broken && (shown === "text" || shown === "markdown" || shown === "table") && <TextView {...viewer} as={shown} />}
              {!broken && (shown === "video" || shown === "audio") && <MediaView {...viewer} sound={shown === "audio"} stepped={stepped} from={onClose ? 0 : askedTime()} onChapters={film.chapters}
                stamps={talk.stamps} onStamp={talk.setActive} />}
              <div className="pv-marks" aria-hidden>
                {[...talk.marks].map(([key, boxes]) => boxes.map((box, index) => (
                  <i key={`${key}${index}`} data-mark={key} className={`${tools.select === "area" ? "area" : "words"}${key === talk.active ? " on" : ""}`} style={box}
                    onClick={() => talk.setActive(key)} />
                )))}
              </div>
            </div>
            {talk.beside && (
              <CommentCards fileId={file.id} foot={talk.timed} mayComment={false} comments={talk.visible} tops={talk.tops} active={talk.active} onActive={talk.setActive}
                draft={null} onDraft={talk.onDraft} onDraftEnd={() => talk.setDraft(null)} change={talk.change} onReply={talk.onReply} />
            )}
          </div>
        </div>
        {film.pane && <div className="pv-side">{film.pane}</div>}
      </div>
      {previous && !full && (
        <button className="pv-step previous" aria-label={t("preview.previous")} title={t("preview.previous")} onClick={previous}>
          <Icon name="left" size={22} />
        </button>
      )}
      {next && !full && (
        <button className="pv-step next" aria-label={t("preview.next")} title={t("preview.next")} onClick={next}>
          <Icon name="right" size={22} />
        </button>
      )}
    </div>
    <div className="toasts" role="status">{done && <div className="toast"><span className="grow">{done}</span></div>}</div>
    {keysShown && <PreviewShortcuts signedOut onClose={() => setKeysShown(false)} />}
    {reporting && <LinkReport file={file} onClose={() => setReporting(false)} />}
    {asking}
    </>
  );
}
