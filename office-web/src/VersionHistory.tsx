// An editor's version history: over the editor's page, the version chosen drawn
// to read on the left under its name or time, with Restore this version beside
// it, and on the right the file's versions (VersionList), each with a menu to
// restore it, name it or make a copy of it. Restoring makes the version the
// file's newest, under the editor's lock (onRestore); the versions before stay.
// A version is read as the editor reads a file it doesn't edit (read.ts), and
// only what it holds apart from the one read before it comes over the network
// (versions.ts).
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { ArrowLeftIcon, CaretDownIcon, CaretUpIcon, KeyboardIcon, PrintIcon } from "@leafen/shared-web/icons";
import { hangulHeld } from "@leafen/shared-web/hangulShut";
import type { HomeKind } from "./kinds";
import { CopyVersion } from "./CopyVersion";
import { readInLight, readPages } from "./read";
import { printSlides } from "./printSlides";
import { t } from "./i18n";
import { Menu, type MenuItem } from "./Menu";
import { besideShown } from "./menus/besidePage";
import { OutlinePane } from "./OutlinePane";
import "./version-pages.css";
import { placeRead, sideOf } from "./pagePlace";
import { showEdits, type Shown } from "./showEdits";
import { colourOf, VersionList } from "./VersionList";
import { allVersions, nameVersion, versionBefore, versionReader, whenOf, type Version } from "./versions";
import type { Content } from "./wopi";
import { saidOf } from "./refusals";
import { WaitingOver } from "./Waiting";

/** How the version is drawn: in the Office Editor's light view (docx, xlsx, pptx), or by rhwp. */
export type Reading = { kind: "docx" | "xlsx" | "pptx" | "hwp"; base: string };

/** The home of each kind read, whose words a copy's window uses. */
const homeOfReading: Record<Reading["kind"], HomeKind> = { docx: "document", xlsx: "spreadsheets", pptx: "presentation", hwp: "hwp" };

/** Whether the changes are highlighted, kept while the page is open, from one opening of the history to the next. */
let highlighting = true;
/** Whether a workbook's version shows the rows nothing changed in, kept the same way. */
let everyRow = false;
/** How long a workbook waits to be compared before it is shown whole, so that one compared at once isn't seen to fold. */
const compareFirst = 400;

export function VersionHistory({ fileId, name, parent, reading, held, language, canRestore, onRestore, onClose }: {
  fileId: string;
  name: string;
  /** The folder the file is in, where a copy goes. */
  parent?: string;
  reading: Reading | null;
  /** The version the editor holds, with its bytes. */
  held: () => Content | null;
  language: string;
  /** Whether the editor holds the file, so a version can be restored. */
  canRestore: boolean;
  onRestore: (version: string) => Promise<void>;
  onClose: () => void;
}) {
  const [versions, setVersions] = useState<Version[] | null>(null);
  const [chosen, setChosen] = useState<string | null>(null);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const [asking, setAsking] = useState<Version | null>(null);
  const [copying, setCopying] = useState<Version | null>(null);
  const [busy, setBusy] = useState(false);
  const [drawing, setDrawing] = useState(true);
  // The version is one its maker keeps from being printed (heldBack.ts).
  const [printHeld, setPrintHeld] = useState(false);
  const [failed, setFailed] = useState("");
  const stage = useRef<HTMLDivElement>(null);
  // How large the version is read — till the person picks a size, a presentation as wide as the room, the others at their own size —, and what is drawn of it
  // before it is printed.
  const [picked, setZoom] = useState<number | "fit" | null>(null);
  const zoom = picked ?? (reading?.kind === "pptx" ? "fit" : 100);
  // A Word file's sidebar beside the version, open as the document's own is.
  const [tabsShown, setTabsShown] = useState(() => besideShown("docx"));
  const drawAll = useRef<() => void>(() => undefined);
  const deck = useRef<HTMLElement | null>(null);
  // What changed in the version against the one before it, whether it is marked, and which of it the arrows came to.
  const [edits, setEdits] = useState<Shown | null>(null);
  const [highlight, setHighlight] = useState(highlighting);
  const [at, setAt] = useState(-1);
  const [unchanged, setUnchanged] = useState(everyRow);
  const all = useRef<Version[]>([]);
  all.current = versions ?? [];
  const reader = useMemo(() => versionReader(fileId, held), [fileId, held]);
  const told = useCallback((error: unknown) => setFailed(saidOf(error)), []);
  useEffect(() => {
    let live = true;
    allVersions(fileId).then((all) => {
      if (!live) return;
      setVersions(all);
      setChosen(all.at(-1)?.id ?? null);
    }, (error: unknown) => live && told(error));
    return () => {
      live = false;
    };
  }, [fileId, told]);
  useEffect(() => {
    const key = (event: KeyboardEvent) => event.key === "Escape" && !menu && !asking && !copying && !busy && onClose();
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [menu, asking, copying, busy, onClose]);
  // The chosen version drawn to read; one chosen after it while it comes or draws wins.
  useEffect(() => {
    if (!chosen || !reading) return;
    const given = new AbortController();
    // Each version is drawn on a page of its own: one that draws late draws where no one looks.
    const into = document.createElement("main");
    into.className = reading.kind === "hwp" ? "hwp-pages" : "light";
    // A document's pages at their own size, zoomed by the zoom over them: not as wide as the window.
    if (reading.kind === "docx") into.dataset.fit = "down";
    const sheets = document.createElement("nav");
    sheets.className = "sheets";
    sheets.hidden = true;
    setDrawing(true);
    setFailed("");
    setEdits(null);
    setAt(-1);
    reader(chosen, given.signal).then(async (bytes) => {
      if (given.signal.aborted) return;
      stage.current?.replaceChildren(into, sheets);
      drawAll.current = () => undefined;
      deck.current = reading.kind === "pptx" ? into : null;
      if (reading.kind === "hwp") (setPrintHeld(hangulHeld(bytes)?.printing ?? false), (drawAll.current = await readPages(reading.base, bytes, into)));
      else await readInLight(reading.base, reading.kind, bytes, name, language, into, sheets);
      if (given.signal.aborted) return;
      const before = versionBefore(all.current, chosen);
      if (reading.kind !== "xlsx") setDrawing(false);
      if (!before && reading.kind !== "xlsx") return;
      if (reading.kind === "xlsx") {
        into.style.visibility = "hidden";
        window.setTimeout(() => (into.style.removeProperty("visibility"), given.signal.aborted || setDrawing(false)), compareFirst);
      }
      const by = all.current.find((version) => version.id === chosen)?.lastModifyingUser;
      into.style.setProperty("--edit-by", colourOf(by?.displayName || by?.emailAddress || ""));
      const older = before ? await reader(before.id, given.signal) : null;
      if (given.signal.aborted) return;
      // What can't be compared is read as it is.
      const shown = await showEdits(reading.kind, reading.base, name, language, { bytes, into, sheets }, older).catch(() => null);
      if (!everyRow) await shown?.rows?.(false);
      if (given.signal.aborted) return;
      into.style.removeProperty("visibility");
      setDrawing(false);
      setEdits(shown);
    }).catch((error: unknown) => {
      if (given.signal.aborted) return;
      setDrawing(false);
      told(error);
    });
    return () => given.abort();
  }, [chosen, reading, name, language, reader, told]);
  // A Word file's pages stand where pagePlace.ts puts them: in the middle, or clear of the sidebar, the room scrolling
  // sideways to them, the sidebar with them; placed again as the room changes and as they are drawn anew.
  const docx = reading?.kind === "docx";
  useLayoutEffect(() => {
    const room = docx && !drawing ? stage.current?.querySelector<HTMLElement>(":scope > main.light.docx") : null;
    const around = stage.current?.parentElement;
    if (!room || !around) return;
    const place = () => {
      const wrapper = room.querySelector<HTMLElement>(":scope > .docx-wrapper");
      const pages = [...room.querySelectorAll<HTMLElement>("section.docx")];
      if (!wrapper || !pages.length) return;
      const placed = placeRead(room.clientWidth, Math.max(...pages.map((page) => page.offsetWidth)), sideOf(tabsShown), zoom);
      room.style.setProperty("--reading-zoom", String(placed.zoom));
      wrapper.style.setProperty("margin-inline-start", `${placed.left / placed.zoom}px`);
    };
    const along = () => around.style.setProperty("--outline-x", `${-Math.abs(room.scrollLeft)}px`);
    place();
    along();
    const resized = new ResizeObserver(place);
    resized.observe(room);
    const drawn = new MutationObserver(place);
    drawn.observe(room, { childList: true });
    room.addEventListener("scroll", along, { passive: true });
    return () => {
      resized.disconnect();
      drawn.disconnect();
      room.removeEventListener("scroll", along);
      around.style.removeProperty("--outline-x");
    };
  }, [docx, drawing, zoom, tabsShown, chosen]);
  // A deck's slides at a size picked are that much of their own: the light view draws each at its own and scales it to the width it is given.
  useLayoutEffect(() => {
    const deck = reading?.kind === "pptx" && !drawing ? stage.current?.querySelector<HTMLElement>(":scope > main.light.pptx") : null;
    const slide = deck?.querySelector<HTMLElement>("[data-slide-index] > div > div");
    if (deck && slide?.offsetWidth) deck.style.setProperty("--slide-own", `${slide.offsetWidth}px`);
  }, [reading, drawing, chosen]);
  const go = (by: number) => {
    if (!edits?.count) return;
    const next = (at + by + edits.count) % edits.count;
    setAt(at < 0 && by < 0 ? edits.count - 1 : next);
    edits.go(at < 0 && by < 0 ? edits.count - 1 : next);
  };
  const print = () => {
    drawAll.current();
    if (highlight) edits?.drawAll?.();
    if (deck.current) void printSlides(deck.current);
    else window.print();
  };
  const newest = versions?.at(-1)?.id;
  // The version whose name is being written, from its menu.
  const [naming, setNaming] = useState<string | null>(null);
  const rename = async (version: Version, written: string | null) => {
    setNaming(null);
    if (written === null || written === (version.name ?? "")) return;
    const show = (as: string | undefined) => setVersions((all) => all?.map((one) => (one.id === version.id ? { ...one, name: as } : one)) ?? null);
    show(written || undefined);
    await nameVersion(fileId, version.id, written).catch((error: unknown) => (show(version.name), told(error)));
  };
  const restore = async (version: Version) => {
    setAsking(null);
    setBusy(true);
    setFailed("");
    await onRestore(version.id).catch(told);
    setBusy(false);
  };
  const itemsOf = (version: Version): MenuItem[] => [
    ...(version.id === newest ? [] : [{ label: t("versions.restore"), disabled: !canRestore || busy, onSelect: () => setAsking(version) }]),
    { label: t(version.name ? "versions.rename" : "versions.giveName"), onSelect: () => (setChosen(version.id), setNaming(version.id)) },
    ...(version.name ? [{ label: t("versions.unname"), onSelect: () => void rename(version, "") }] : []),
    { label: t("versions.copy"), disabled: busy, onSelect: () => setCopying(version) },
  ];
  const shown = versions?.find((version) => version.id === chosen);
  return (
    <div className="versions-page" role="dialog" aria-modal="true" aria-label={t("editor.versions")}>
      <div className="versions-view">
        <div className="versions-top">
          <button className="round" aria-label={t("versions.back")} title={t("versions.back")} onClick={onClose}>
            <ArrowLeftIcon size={24} />
          </button>
          <span className="versions-when" title={shown?.name || undefined}>{shown ? shown.name || whenOf(shown.modifiedTime, language, true) : ""}</span>
          {shown && shown.id !== newest && (
            <button className="pill primary" disabled={!canRestore || busy} title={canRestore ? undefined : t("versions.cantRestore")} onClick={() => setAsking(shown)}>
              {t("versions.restore")}
            </button>
          )}
        </div>
        {failed ? <div className="office-banner" role="alert">{failed}</div> : reading ? (
          <div className="versions-tools">
            {/* A workbook's view has its own zoom under its sheets: here, print and the zoom are greyed. */}
            <button className="round small" aria-label={t("versions.print")} title={t("versions.print")} disabled={drawing || reading.kind === "xlsx" || printHeld} onClick={print}><PrintIcon /></button>
            <select value={zoom} aria-label={t("versions.zoom")} title={t("versions.zoom")} disabled={reading.kind === "xlsx"} onChange={(event) => setZoom(event.target.value === "fit" ? "fit" : Number(event.target.value))}>
              <option value="fit">{t("view.fit")}</option>
              <hr />
              {[50, 75, 90, 100, 125, 150, 200].map((percent) => <option key={percent} value={percent}>{percent}%</option>)}
            </select>
            {/* The input tools after a rule, greyed where none are turned on, as they are here. */}
            <span className="versions-rule" />
            <span className="versions-input" aria-disabled="true" title={t("versions.inputTools")}>
              <KeyboardIcon size={20} /><span aria-hidden>▾</span>
            </span>
            {/* Where the arrows came to among the changes is said; a workbook's are counted whether they are highlighted or not. */}
            {edits && (highlight || edits.rows) && (
              <span className="versions-count" role="status">
                {at >= 0 ? t("versions.editAt", { at: at + 1, count: edits.count }) : t("versions.edits", { count: edits.count })}
                <button className="round small" disabled={!edits.count} aria-label={t("versions.editBefore")} title={t("versions.editBefore")} onClick={() => go(-1)}><CaretUpIcon size={16} /></button>
                <button className="round small" disabled={!edits.count} aria-label={t("versions.editAfter")} title={t("versions.editAfter")} onClick={() => go(1)}><CaretDownIcon size={16} /></button>
              </span>
            )}
          </div>
        ) : <div />}
        <div className="versions-reading" aria-busy={drawing || busy}>
          {docx && !failed && <OutlinePane shown={tabsShown} onToggle={() => setTabsShown((was) => !was)} />}
          {(drawing || busy) && !failed && <WaitingOver />}
          <div className={`versions-stage${highlight ? "" : " plain"}`} data-zoom={zoom} ref={stage} style={zoom === "fit" ? undefined : ({ "--reading-zoom": zoom / 100 } as React.CSSProperties)} />
        </div>
      </div>
      <VersionList fileId={fileId} versions={versions} chosen={chosen} naming={naming} language={language} highlight={highlight} onHighlight={(on) => setHighlight((highlighting = on))}
        unchanged={reading?.kind === "xlsx" ? unchanged : undefined} onUnchanged={(on) => (setUnchanged((everyRow = on)), void edits?.rows?.(on))} onChoose={setChosen}
        onMenu={(version, x, y) => setMenu({ items: itemsOf(version), x, y })} onName={(version, written) => void rename(version, written)} onFailed={told} />
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} />}
      {asking && (
        <div className="scrim">
          <div className="dialog" role="dialog" aria-modal="true" aria-labelledby="restore-title"
            onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), setAsking(null))}>
            <h2 id="restore-title">{t("versions.restoreTitle")}</h2>
            <p>{t("versions.restoreBody", { when: whenOf(asking.modifiedTime, language, true) })}</p>
            <div className="dialog-buttons">
              <button className="pill text" onClick={() => setAsking(null)}>{t("home.cancel")}</button>
              <button className="pill text" autoFocus onClick={() => void restore(asking)}>{t("versions.restoreYes")}</button>
            </div>
          </div>
        </div>
      )}
      {copying && <CopyVersion fileId={fileId} name={name} kind={reading ? homeOfReading[reading.kind] : null} parent={parent}
        version={copying} language={language} onClose={() => setCopying(null)} onFailed={told} />}
    </div>
  );
}
