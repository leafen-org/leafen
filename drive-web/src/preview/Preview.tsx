// A file previewed: over the page, with the items beside it in the list to
// go on to, or alone at its own address (/drive/file/d/<ID>/view). Its kind
// decides how it is drawn and which tools it has; the comments on it stand
// beside it, each at its part.
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { api, ApiError, type DriveFile } from "../api";
import { useActions } from "../files/actions";
import { Details } from "../files/Details";
import { LabelPanel } from "../labels/LabelSection";
import { editorKind, editorName, officeIsOff, openEditor, useEditor } from "../files/editors";
import { openOutside, outsideEditorsFor } from "../files/outside";
import { riskOf, riskWords } from "../files/risky";
import { shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { OutsideMark } from "../share/OutsideMark";
import { useQuickShare } from "../share/quickShare";
import type { MenuItem } from "../Menu";
import { AccountMenu } from "../shell/AccountMenu";
import { mac } from "../shell/keys";
import { useDrive } from "../state";
import { AccessNeeded } from "../views/AccessNeeded";
import { ArchiveView } from "./ArchiveView";
import { CommentCards } from "./CommentCards";
import { CommentNotices } from "./CommentDialogs";
import { FindBar } from "./FindBar";
import { Head, Split, ToolRow, type HeadMenu } from "./Head";
import { ImageView } from "./ImageView";
import { fitOf, gutterOf, nextZoom, seenAs, seenTools, shownAs, startsFitted, toolsOf, type Shown } from "./kinds";
import { MediaView, playKey } from "./MediaView";
import { previewMenus } from "./menus";
import { OfficeView } from "./OfficeView";
import type { PdfDocument } from "./pdf";
import { PdfThumbs, PdfView } from "./PdfView";
import { PreviewShortcuts } from "./PreviewShortcuts";
import { SignTool, useSigning } from "../signing/useSigning";
import { printFile } from "./print";
import { useHadFile } from "./store";
import { onlySeen } from "./seen";
import { TextView } from "./TextView";
import { useCommenting } from "./useCommenting";
import { Waiting } from "./Waiting";
import { usePages } from "./usePages";
import "./preview.css";
import { tabTitle } from "../shell/tabTitle";
import { fileEdits, gone } from "../files/shown";

const SIDE = 306; // the comments' column: a card and the space before it

export type PreviewProps = {
  id: string;
  /** Closes the preview over the page; none for one at its own address. */
  onClose?: () => void;
  previous?: (() => void) | null;
  next?: (() => void) | null;
  /** The approval it is opened at, shown beside it. */
  approval?: string;
  /** Who is signed in, whose account card the picture at the corner opens; for one at its own address. */
  session?: Session;
};

export function Preview({ id, onClose, previous, next, approval = "", session }: PreviewProps) {
  const { fail, openDialog, dialog, tick, lost, setFocused, setDetailsPart } = useDrive();
  const actions = useActions();
  // As the page has it from the first frame, where it has it, while it is read again (store.ts).
  const [file, setFile] = useHadFile(id);
  const [missing, setMissing] = useState<boolean | "gone">(false);
  const [failed, setFailed] = useState<{ message?: string; shut?: boolean } | null>(null);
  const [natural, setNatural] = useState<{ width: number; height: number } | null>(null);
  const [zoom, setZoom] = useState(100);
  const [pdf, setPdf] = useState<PdfDocument | null>(null);
  const [thumbs, setThumbs] = useState(true);
  const [written, setWritten] = useState(false);
  const [side, setSide] = useState<"details" | "approvals" | "labels" | null>(null);
  const [find, setFind] = useState(false);
  const [findAsk, setFindAsk] = useState<{ by: 1 | -1; times: number }>({ by: 1, times: 0 });
  const [openMenu, setOpenMenu] = useState<HeadMenu | null>(null);
  const [headHidden, setHeadHidden] = useState(false);
  const [full, setFull] = useState(false);
  const [drawn, setDrawn] = useState(0);
  const [room, setRoom] = useState({ width: 800, height: 500 });
  const root = useRef<HTMLDivElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  const doc = useRef<HTMLDivElement>(null);
  const seen = onlySeen(file);
  const shown: Shown = !file ? "none" : seen ? seenAs(shownAs(file)) : shownAs(file);
  const broken = failed !== null || missing !== false || (file !== null && shown === "none");
  // A workbook its viewer may not take shows its sheets as tabs, as the original's, not numbered pages.
  const sheeted = Boolean(pdf?.sheets?.length);
  // As the original's, a picture within half its frame each way has nothing to zoom: it comes without the tools.
  const little = shown === "image" && (!natural || (natural.width <= (room.width - 16) / 2 && natural.height <= room.height / 2));
  const tools = broken ? toolsOf("none") : { ...(seen ? seenTools : toolsOf)(shown), ...(sheeted ? { pages: false } : {}), ...(little ? { zoom: null } : {}) };
  // An editor takes the whole file, which one who may only see it doesn't get.
  const editing = file && !seen ? editorKind(file.mimeType) : null;
  const editors = useEditor(editing);
  const risk = file ? riskOf(file) : null;
  const mayDownload = file?.capabilities?.canDownload !== false;
  const { pages, goPage } = usePages({ doc, stage, drawn, on: tools.pages, count: pdf?.numPages, id });
  const talk = useCommenting({ file, doc, select: tools.select, pages: pages?.count ?? 1, drawn, zoom, room, off: broken, timed: shown === "video" });
  // A picture's frame: 24 each side of it and the scroll bar's place, and the comments' when they stand beside.
  const frame = { width: room.width - 16 - (talk.beside ? SIDE : 0), height: room.height };
  const signs = useSigning({ file, pdf: shown === "pdf" && !broken, doc, at: pages?.at ?? 0, alone: !onClose, redrawn: [drawn, zoom, room, talk.beside, side] });

  useEffect(() => {
    let live = true;
    api.get(id).then(
      (found) => {
        if (!live) return;
        setFile(found);
        // An editor's head opens the file here with one of its dialogs up, and a notice with its comment.
        const asked = new URLSearchParams(window.location.search);
        if (!onClose && (asked.has("dialog") || asked.has("disco"))) {
          window.history.replaceState(window.history.state, "", window.location.pathname);
          const wanted = asked.get("dialog");
          if (wanted === "share") actions.share(found);
          else if (wanted === "move") actions.move([found]);
          else if (wanted === "versions") actions.versions(found);
          if (asked.get("disco")) (talk.setActive(asked.get("disco")), talk.setShown("all"));
        }
      },
      (error: unknown) => {
        if (!live) return;
        // Gone for good, or out of the person's reach, while the list still showed it: the lists let it go as the preview says so.
        if (error instanceof ApiError && (error.status === 404 || error.status === 403)) {
          // What shows is this item, as far as it was known, never the one shown before it — nor its name once items went from reach.
          setFile((now) => (now?.id === id && !lost ? now : null));
          setMissing(error.gone ? "gone" : true);
          fileEdits.show(gone([id]));
        } else fail(error);
      },
    );
    return () => void (live = false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, fail, tick, lost]);
  // Another item starts as it opens: its own size, its comments, nothing picked.
  useEffect(() => {
    setFailed(null);
    setZoom(100);
    setNatural(null);
    setWritten(false);
    setFind(false);
    if (onClose) talk.reset();
    setMissing(false);
    stage.current?.scrollTo(0, 0);
    // The keyboard starts on what is shown, so Space and the arrows move through it, as the original's.
    (stage.current ?? root.current)?.focus({ preventScroll: true });
  }, [id]);
  useEffect(() => setFailed(null), [file?.headRevisionId]);
  useEffect(() => void (file && !onClose && (document.title = tabTitle(file.name))), [file, onClose]);
  // Someone who opened it to see it has seen it.
  useEffect(() => {
    if (file?.id) void api.update(file.id, { viewedByMeTime: new Date().toISOString() }).catch(() => undefined);
  }, [file?.id]);
  // The keyboard stays in the preview while it covers the page.
  useEffect(() => {
    const stay = () =>
      window.setTimeout(() => {
        if ((!document.activeElement || document.activeElement === document.body) && !document.querySelector(".scrim, .menu-layer")) (stage.current ?? root.current)?.focus({ preventScroll: true });
      });
    window.addEventListener("focusout", stay);
    return () => window.removeEventListener("focusout", stay);
  }, []);
  useEffect(() => {
    const follow = () => setFull(document.fullscreenElement !== null);
    document.addEventListener("fullscreenchange", follow);
    return () => document.removeEventListener("fullscreenchange", follow);
  }, []);
  useLayoutEffect(() => {
    const box = stage.current;
    if (!box) return;
    const read = () => setRoom({ width: Math.max(200, box.clientWidth - 2 * gutterOf(shown)), height: Math.max(150, box.clientHeight - 80) });
    read();
    const watch = new ResizeObserver(read);
    watch.observe(box);
    return () => watch.disconnect();
  }, [file === null, shown]);

  const onDrawn = useCallback(() => setDrawn((times) => times + 1), []);
  const onFailed = useCallback((failure?: NonNullable<typeof failed>) => setFailed(failure ?? {}), []);
  // Pages drawn later than the rest move what stands on them.
  useEffect(() => {
    const box = doc.current;
    if (!box) return;
    let waiting = 0;
    const again = () => {
      window.cancelAnimationFrame(waiting);
      waiting = window.requestAnimationFrame(onDrawn);
    };
    const watch = new ResizeObserver(again);
    watch.observe(box);
    box.addEventListener("drawn", again, true);
    return () => {
      window.cancelAnimationFrame(waiting);
      watch.disconnect();
      box.removeEventListener("drawn", again, true);
    };
  }, [onDrawn, id]);

  // ---- what its menus and keys do ----
  const stepZoom = useCallback((by: 1 | -1) => setZoom((now) => nextZoom(now, by, shown === "image")), [shown]);
  const fitAt = useRef(0); // the size the page was last fitted at: its button says Fit while it still is; the stage as it is now
  const fitZoom = () => setZoom((fitAt.current = fitOf(stage.current ? Math.max(200, stage.current.clientWidth - 2 * gutterOf(shown)) : room.width)));
  // Where a page is wider than the window, it starts as wide as the window (an Office file's as the original's, kinds.ts).
  const tight = startsFitted(shown, tools, room.width);
  useEffect(() => {
    if (tight) fitZoom();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, tight]);
  const fullScreen = () => void (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen?.());
  const download = () => file && mayDownload && void actions.download([file]);
  const print = () => file && mayDownload && tools.print && void printFile(file, shown).catch(fail);
  const openAlone = () => file && window.open(`/drive/file/d/${file.id}/view`, "_blank", "noopener");
  const showDetails = () => {
    if (file) setFocused(file);
    setSide((now) => (now === "details" ? null : "details"));
  };
  // The file menu's approvals and security limitations open the pane at them, as the original's.
  const showPane = (pane: "details" | "approvals", part: "limits" | null = null) => {
    if (file) setFocused(file);
    setDetailsPart(part);
    setSide(pane);
  };
  const reviewed = approval !== "" && side === "approvals";
  const known = file?.id === id;
  useEffect(() => {
    if (approval && known) showPane("approvals");
  }, [approval, known]); // eslint-disable-line react-hooks/exhaustive-deps
  const quick = useQuickShare(file);
  const openItems: MenuItem[] = file
    ? [
        ...(onClose ? ([{ label: t("menu.newTab"), icon: "open", onSelect: openAlone }] as MenuItem[]) : []),
        ...(editing && !officeIsOff() ? ([{ label: t(editorName), icon: "edit", disabled: !editors, onSelect: () => openEditor(file) }] as MenuItem[]) : []),
        ...outsideEditorsFor(file).map((editor): MenuItem => ({ label: editor.name, icon: "open", onSelect: () => openOutside(file, editor) })),
      ]
    : [];
  const menus = file
    ? previewMenus(file, {
        shown, broken, tools, zoom, openItems, mayDownload, talk, actions, download, print, stepZoom, fullScreen,
        thumbnails: pdf && !sheeted ? { label: t("preview.thumbnails"), checked: thumbs, onSelect: () => setThumbs(!thumbs) } : null,
        details: showDetails,
        approvals: () => showPane("approvals"),
        limits: () => showPane("details", "limits"),
        sign: signs.offer,
        labels: () => setSide("labels"),
        resetZoom: () => setZoom(100),
        find: () => setFind(true),
        notices: () => openDialog(<CommentNotices file={file} />),
        shortcuts: () => openDialog(<PreviewShortcuts />),
      })
    : [];

  const keys = (event: KeyboardEvent) => {
    if (dialog || document.querySelector(".scrim, .menu-layer")) return;
    const target = event.target instanceof HTMLElement ? event.target : null;
    if (target?.closest("input:not([type=range]), textarea, select, [contenteditable]")) return;
    const command = mac ? event.metaKey : event.ctrlKey;
    const act = (run: () => void) => {
      event.preventDefault();
      event.stopImmediatePropagation();
      run();
    };
    if (event.ctrlKey && event.altKey) {
      const menu = ({ KeyF: "file", KeyV: "view", KeyI: "insert", KeyT: "tools", KeyH: "help" } as Record<string, HeadMenu>)[event.code];
      if (menu && menus.some(([name]) => name === menu)) act(() => setOpenMenu(menu));
      return;
    }
    // ⌘ with ⌥ is another key: ⌥⌘P over a preview prints nothing, as the original's.
    if (command && event.altKey) return;
    if (command) {
      if (event.code === "KeyD") act(() => download());
      else if (event.code === "KeyP" && tools.print) act(() => print());
      else if (event.code === "KeyF" && tools.find) act(() => setFind(true));
      else if (event.code === "KeyG" && tools.find) act(() => (find ? setFindAsk((was) => ({ by: event.shiftKey ? -1 : 1, times: was.times + 1 })) : setFind(true)));
      else if (event.code === "Slash") act(() => openDialog(<PreviewShortcuts />));
      return;
    }
    if (event.altKey) return;
    if ((shown === "video" || shown === "audio") && playKey(event)) return act(() => undefined);
    switch (event.key) {
      case "Escape":
        if (talk.picking || talk.draft || talk.selected) return act(() => void talk.letGo());
        if (find) return act(() => setFind(false));
        if (talk.active) return act(() => talk.setActive(null));
        // A side pane open goes first, as the original's: the next Escape closes the preview.
        if (side) return act(() => setSide(null));
        if (onClose) act(onClose);
        return;
      case "ArrowLeft":
      case "ArrowRight": {
        const step = event.key === "ArrowLeft" ? previous : next;
        // A slider's arrows are its own.
        if (!step || event.shiftKey || target?.matches("input")) return;
        return act(step);
      }
      case "+":
      case "=":
        if (tools.zoom) act(() => stepZoom(1));
        return;
      case "-":
        if (tools.zoom) act(() => stepZoom(-1));
        return;
    }
    if (event.shiftKey) return;
    if (event.code === "KeyS" && file && !file.trashed) act(() => void actions.star([file], true));
    // D opens the details, as the original's, and asked again leaves them open.
    else if (event.code === "KeyD") act(() => (file && setFocused(file), setSide("details")));
    // O opens the file where the original's opens it in its own app, a new tab; a sound has none there, and O does nothing.
    else if (event.code === "KeyO" && file) act(() => (editing && editors ? openEditor(file) : onClose && shown !== "audio" ? openAlone() : undefined));
    else if (pages && event.code === "KeyJ") act(() => goPage(Math.min(pages.count - 1, pages.at + 1)));
    else if (pages && event.code === "KeyK") act(() => goPage(Math.max(0, pages.at - 1)));
  };
  const latestKeys = useRef(keys);
  latestKeys.current = keys;
  useEffect(() => {
    const listen = (event: KeyboardEvent) => latestKeys.current(event);
    window.addEventListener("keydown", listen, true);
    return () => window.removeEventListener("keydown", listen, true);
  }, []);

  if (missing && !onClose) return <AccessNeeded id={id} gone={missing === "gone" ? "file" : undefined} />;
  const viewer = { file: file as DriveFile, zoom, onDrawn, onFailed };
  // What stands beside the document keeps its room: the comments after it, the pages small before it.
  const sides = { ["--side" as string]: talk.beside ? `${SIDE}px` : "0px", ["--start" as string]: pdf && thumbs && !broken && !sheeted ? "192px" : "0px" };
  return (
    <div
      className={`preview${onClose ? "" : " alone"}${headHidden || full ? " bare" : ""}${full ? " full" : ""}${side || signs.panel ? " with-details" : ""}${talk.picking ? " commenting" : ""}`}
      role="dialog"
      aria-modal={onClose ? true : undefined}
      aria-label={file?.name ?? t("app.loading")}
      tabIndex={-1}
      ref={root}
    >
      {signs.band ?? (reviewed && (
        <div className="sign-band">
          <Icon name="initials" size={22} /> <span className="sign-band-said">{t("details.tabApprovals")}</span>
        </div>
      ))}
      <Head
        file={file}
        menus={menus}
        openMenu={openMenu}
        setOpenMenu={setOpenMenu}
        onClose={onClose}
        mark={quick.outside && <OutsideMark />}
        onRename={() => file && actions.rename(file)}
        onLabels={() => setSide("labels")}
        onMove={file && !file.trashed && file.capabilities?.canMoveItemWithinDrive !== false ? () => actions.move([file]) : undefined}
        opener={
          file && (
            <>
              {signs.save}
              {onClose && (!editing || file.trashed) && (
                <button className="pv-round" aria-label={t("menu.newTab")} title={t("menu.newTab")} onClick={openAlone}>
                  <Icon name="open" size={20} />
                </button>
              )}
              {editing && editors && !file.trashed && (
                <Split
                  label={t("preview.openInEditor")}
                  icon={<KindIcon kind={shownKind(file)} size={18} />}
                  items={openItems}
                  moreLabel={t("preview.openWith")}
                  onClick={() => openEditor(file)}
                />
              )}
            </>
          )
        }
      >
        {file && !file.trashed && (
          <Split
            primary
            label={t("menu.share")}
            icon={<Icon name={file.shared ? "people" : "lock"} size={18} />}
            items={quick.items}
            moreLabel={t("preview.quickShare")}
            dot={quick.waiting ? t("share.requests") : undefined}
            onClick={() => actions.share(file)}
          />
        )}
        {!onClose && session && <AccountMenu session={session} />}
      </Head>
      <ToolRow
        tools={tools}
        zoom={zoom}
        setZoom={setZoom}
        stepZoom={stepZoom}
        fitZoom={fitZoom} fitted={tight && zoom === fitAt.current}
        pages={pages}
        onGo={goPage}
        onDownload={download}
        mayDownload={mayDownload}
        onPrint={print}
        onFull={fullScreen}
        onDetails={showDetails}
        onComment={talk.allowed ? talk.start : undefined} commentKinds={talk.kinds}
        more={<SignTool offer={signs.offer} />} moreItems={signs.offer && typeof signs.offer === "object" ? [signs.offer] : []}
        commenting={talk.picking || talk.draft !== null}
        onHide={onClose ? undefined : () => setHeadHidden(!headHidden)}
        hidden={headHidden}
        mode={
          shown === "markdown" && !broken ? (
            <span className="pv-mode" role="group">
              <button aria-pressed={written} className={written ? "on" : ""} onClick={() => setWritten(true)}>
                <Icon name={written ? "check" : "code"} size={16} /> {t("preview.markdown")}
              </button>
              <button aria-pressed={!written} className={written ? "" : "on"} onClick={() => setWritten(false)}>
                <Icon name={written ? "eye" : "check"} size={16} /> {t("menu.preview")}
              </button>
            </span>
          ) : undefined
        }
      />
      {risk && (
        <p className="pv-risk" role="alert">
          <Icon name="warning" size={18} /> {riskWords(risk)}
        </p>
      )}
      {talk.picking && (
        <div className="pv-hint" role="status">
          {t(tools.select === "area" ? "comment.pickArea" : "comment.pickText")}
          <button className="icon-button small" aria-label={t("preview.close")} onClick={() => talk.setPicking(false)}>
            <Icon name="close" size={18} />
          </button>
        </div>
      )}
      {find && tools.find && <FindBar doc={() => doc.current} pdf={pdf} drawn={drawn} ask={findAsk} onClose={() => setFind(false)} />}
      <div className="pv-body">
        {pdf && thumbs && !broken && !sheeted && <PdfThumbs pdf={pdf} at={pages?.at ?? 0} onGo={goPage} />}
        <div
          className={`pv-stage${shown === "sheet" && !broken ? " filled" : ""}${zoom > 100 && shown === "image" ? " movable" : ""}`}
          ref={stage}
          tabIndex={-1}
          onPointerUp={talk.onSelected}
          onMouseDown={(event) => {
            const at = event.target as HTMLElement;
            const onBar = at === stage.current && event.nativeEvent.offsetX > at.clientWidth;
            if (event.button !== 0 || onBar || at.closest("[data-mark], .pv-comments article, .menu-layer, .pv-add-comment, .sign-field")) return;
            // A press elsewhere lets go of the comment read; beside the document it closes the preview, as the original's.
            if (at.closest(".pv-doc")) return talk.setActive(null);
            if (talk.active || talk.draft || talk.picking) return (talk.setActive(null), talk.picking ? undefined : talk.setDraft(null));
            if (!window.getSelection()?.isCollapsed) return;
            onClose?.();
          }}
        >
          <div className={`pv-ground${shown === "table" && !broken ? " left" : ""}`} style={sides}>
            <div className={seen ? "pv-doc seen" : "pv-doc"} ref={doc} onPointerDown={talk.onArea} onContextMenu={(event) => seen && event.preventDefault()}>
              {file && broken && !missing && (
                <NoPreview file={file} message={failed?.message} onDownload={mayDownload && !failed?.shut ? download : undefined} onOpen={editing && editors ? () => openEditor(file) : undefined} />
              )}
              {/* One gone, or out of reach, says it can't be shown, as the original's: the download is still offered where it was. */}
              {missing && <NoPreview file={file} unreachable onDownload={file && mayDownload ? download : undefined} />}
              {file && !broken && shown === "image" && <ImageView key={file.id} {...viewer} onNatural={setNatural} room={frame} />}
              {file && !broken && shown === "pdf" && <PdfView key={file.id} {...viewer} onDocument={setPdf} />}
              {file && !broken && (shown === "office" || shown === "sheet") && <OfficeView key={file.id} {...viewer} />}
              {file && !broken && (shown === "text" || shown === "markdown" || shown === "table") && <TextView key={file.id} {...viewer} as={shown === "markdown" && written ? "text" : shown} />}
              {file && !broken && shown === "archive" && <ArchiveView key={file.id} {...viewer} />}
              {file && !broken && (shown === "video" || shown === "audio") && <MediaView key={file.id} {...viewer} sound={shown === "audio"} stamps={talk.stamps} onStamp={talk.setActive} />}
              {!file && !missing && <Waiting />}
              <div className="pv-marks" aria-hidden>
                {[...talk.marks].map(([key, boxes]) =>
                  boxes.map((box, index) => (
                    <i
                      key={`${key}${index}`}
                      data-mark={key}
                      className={`${tools.select === "area" ? "area" : "words"}${key === talk.active || key === "draft" ? " on" : ""}`}
                      style={box}
                      onClick={() => key !== "draft" && talk.setActive(key)}
                    />
                  )),
                )}
                {talk.area && <i className="area on" style={talk.area} />}
              </div>
              {signs.layer}
              {talk.selected && !talk.draft && (
                <button
                  className="pv-add-comment"
                  style={{ top: talk.selected.top }}
                  aria-label={t("comment.add")}
                  title={t("comment.add")}
                  onMouseDown={(event) => event.preventDefault()}
                  onClick={() => talk.selected && talk.begin(talk.selected.draft)}
                >
                  <Icon name="comment" size={20} />
                </button>
              )}
            </div>
            {talk.beside && file && (
              <CommentCards
                fileId={file.id} foot={talk.timed}
                mayComment={talk.allowed}
                comments={talk.visible}
                tops={talk.tops}
                active={talk.active}
                onActive={talk.setActive}
                draft={talk.draftCard}
                onDraft={talk.onDraft}
                onDraftEnd={() => talk.setDraft(null)}
                change={talk.change}
                onReply={talk.onReply}
              />
            )}
          </div>
        </div>
        {file && (signs.panel || side) && (
          <div className="pv-side">
            {signs.panel ?? (side === "labels" ? (
              <LabelPanel file={file} onClose={() => setSide(null)} />
            ) : (
              <Details onClose={() => setSide(null)} title={t(side === "approvals" ? "details.tabApprovals" : "menu.details")} only={side === "approvals" ? "approvals" : "details"} approval={approval} />
            ))}
          </div>
        )}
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
      <span className="unseen" role="status">
        {file ? t("preview.showing", { name: file.name }) : ""}
      </span>
    </div>
  );
}

function NoPreview({ file, message, unreachable = false, onDownload, onOpen }: {
  file: DriveFile | null; message?: string; unreachable?: boolean; onDownload?: () => void; onOpen?: () => void;
}) {
  return (
    <div className="pv-card">
      <h2>{t(unreachable ? "preview.unreachableTitle" : message ? "preview.failedTitle" : "preview.noPreview")}</h2>
      {(unreachable || message) && <p>{unreachable ? t("preview.unreachableBody") : message}</p>}
      <div className="pv-card-actions">
        {onDownload && (
          <button className="pill-button primary" onClick={onDownload}>
            <Icon name="download" size={18} /> {t("preview.download")}
          </button>
        )}
        {onOpen && file && (
          <button className="pill-button" onClick={onOpen}>
            <KindIcon kind={shownKind(file)} size={18} /> {t("preview.open")}
          </button>
        )}
      </div>
    </div>
  );
}
