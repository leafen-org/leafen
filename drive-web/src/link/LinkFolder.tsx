// A folder read with no sign-in: what is open in it, as a list or a grid, to
// go into, to look at and to download — one, those picked, or all as a zip.
// Its path starts at the folder that is open: what is above it isn't told.
// The list right under its title with no bar over it, its order at the head's
// end, and a line's download under the pointer.
import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent, type ReactNode } from "react";
import { PageMenu, type MenuItem } from "../Menu";
import { sortsInOrder } from "../menuOrder";
import { serverPath } from "@leafen/shared-web/serverOrigin";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { endOf } from "@leafen/shared-web/readingSides";
import type { DriveFile } from "../api";
import { FOLDER, FOLDER_DEPTH, SHORTCUT } from "../driveTypes";
import { gridOf, useFit, type Column } from "../files/columns";
import { readWithLink } from "../files/editors";
import { ListEnd, usePages } from "../files/pages";
import { useAskedFirst } from "../files/risky";
import { SortArrow } from "../files/SortArrow";
import { formatSize, formatWhen, kindName, shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { previewId } from "../preview/store";
import { saidOf } from "../refusals";
import { go } from "../router";
import { useTabTitle } from "../shell/tabTitle";
import { offItems, ViewList, ViewTop } from "../shell/View";
import { LinkFile } from "./LinkFile";
import { SignInButton } from "./LinkPage";
import { listLinked, readLinked, saveLinked, type LinkedSort } from "./linkApi";

const COLUMNS: Column[] = ["modified", "size"];
/** Whether an item is a folder, or leads to one. */
const opensFolder = (file: DriveFile) => file.mimeType === FOLDER || file.shortcutDetails?.targetMimeType === FOLDER;
/** The item an item stands for: what a shortcut points to. */
const behind = (file: DriveFile) => (file.mimeType === SHORTCUT ? (file.shortcutDetails?.targetId ?? file.id) : file.id);
const LAYOUT = "leafen:drive:link-layout";

/** The folders above one that are open too, the topmost first, and the folder itself. */
function useTrail(folder: DriveFile): DriveFile[] {
  const [trail, setTrail] = useState<DriveFile[]>([folder]);
  useEffect(() => {
    let live = true;
    (async () => {
      const path = [folder];
      for (let above = folder.parents?.[0]; above && path.length <= FOLDER_DEPTH; ) {
        const one = await readLinked(above).catch(() => null);
        if (!one) break;
        path.unshift(one);
        above = one.parents?.[0];
      }
      if (live) setTrail(path);
    })().catch(() => undefined);
    return () => {
      live = false;
    };
  }, [folder]);
  return trail;
}

export function LinkFolder({ folder }: { folder: DriveFile }) {
  const trail = useTrail(folder);
  const [sort, setSort] = useState<LinkedSort>({ key: "name", descending: false, foldersFirst: true });
  const [grid, setGrid] = useState(() => window.localStorage.getItem(LAYOUT) === "grid");
  const [said, setSaid] = useState("");
  // How many files the last zip left out, which the person may not download.
  const [leftOut, setLeftOut] = useState(0);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [anchor, setAnchor] = useState<string | null>(null);
  const [opened, setOpened] = useState<DriveFile | null>(null);
  const [stepped, setStepped] = useState(false);
  useTabTitle(folder.name);
  const fail = useCallback((error: unknown) => setSaid(saidOf(error)), []);
  const { items: files, more } = usePages(
    (token) => listLinked(folder.id, sort, token).then((answer) => ({ items: answer.files, next: answer.nextPageToken })),
    `${folder.id}\n${sort.key}\n${sort.descending}`, 0, fail,
  );
  const choose = (next: boolean) => (setGrid(next), window.localStorage.setItem(LAYOUT, next ? "grid" : "list"));
  const [asking, askFirst] = useAskedFirst();
  const save = (which: DriveFile[]) =>
    askFirst(which, () => (setSaid(""), setLeftOut(0), void saveLinked(which, (file) => file.mimeType === FOLDER, setSaid).then(setLeftOut)));
  const chosen = (files ?? []).filter((file) => picked.has(file.id));
  // What a shortcut leads to is opened and not saved, as a zip leaves shortcuts out.
  const savable = chosen.filter((file) => file.capabilities?.canDownload === true);

  const look = async (file: DriveFile, step = false) => {
    const id = behind(file);
    const found = file.mimeType === SHORTCUT ? await readLinked(id).catch(() => null) : file;
    if (!found) return;
    readWithLink(found.id);
    setOpened(found);
    setStepped(step);
  };
  const open = (file: DriveFile) => (opensFolder(file) ? go(`/drive/folders/${behind(file)}`) : void look(file));
  const beside = (by: 1 | -1) => {
    const among = (files ?? []).filter((file) => !opensFolder(file));
    const at = among.findIndex((file) => previewId(file) === opened?.id);
    return at < 0 ? undefined : among[at + by];
  };
  const use = {
    press: (file: DriveFile, event: MouseEvent) => {
      // A finger opens what it presses; a mouse picks it, and opens it pressed twice.
      if (window.matchMedia("(pointer: coarse)").matches) return open(file);
      const list = files ?? [];
      if (event.shiftKey && anchor) {
        const [from, to] = [list.findIndex((one) => one.id === anchor), list.findIndex((one) => one.id === file.id)].sort((a, b) => a - b);
        return setPicked(new Set(list.slice(from, to + 1).map((one) => one.id)));
      }
      const next = new Set(event.metaKey || event.ctrlKey ? picked : []);
      if (!next.delete(file.id)) next.add(file.id);
      setPicked(next);
      setAnchor(file.id);
    },
    open,
    // A picked line's download takes every picked one that may be downloaded.
    save: (file: DriveFile) => save(picked.has(file.id) && savable.length > 1 ? savable : [file]),
  };
  const step = (by: 1 | -1) => {
    const other = beside(by);
    return other ? () => void look(other, true) : null;
  };
  const sorted = (key: LinkedSort["key"], label: ReactNode) => (
    <button className={`column-sort${sort.key === key ? " on" : ""}`} onClick={() => setSort({ ...sort, key, descending: sort.key === key ? !sort.descending : key !== "name" })}>
      {label}
      {sort.key === key && <SortArrow descending={sort.descending} />}
    </button>
  );
  return (
    <>
      <div className="link-folder" inert={opened !== null}>
        <header className="header">
          <span className="brand">
            <img className="brand-mark" src={serviceIconUrl("drive", 40)} srcSet={serviceIconSrcSet("drive", 40)} alt="" width={40} height={40} />
            <span className="brand-name">{t("app.name")}</span>
          </span>
          <span className="grow" />
          <SignInButton />
        </header>
        <main className="main">
          <div className="file-view" onClick={(event) => offItems(event) && setPicked(new Set())}>
            <ViewTop>
              <div className="view-head">
                <h1 className="view-title">
                  <nav className="breadcrumb" aria-label={t("path.label")}>
                    {trail.map((one, index) => (
                      <span key={one.id} className={`crumb-part${index === trail.length - 1 ? " now" : ""}`}>
                        {index > 0 && <Icon name="right" size={18} />}
                        {index === trail.length - 1
                          ? <span className={`crumb current${index ? "" : " lead"}`} aria-current="page"><span className="crumb-name">{one.name}</span></span>
                          : <button className={`crumb${index ? "" : " lead"}`} onClick={() => go(`/drive/folders/${one.id}`)}><span className="crumb-name">{one.name}</span></button>}
                      </span>
                    ))}
                  </nav>
                </h1>
                <div className="view-tools">
                  {folder.capabilities?.canDownload === true && files !== null && files.length > 0 && (
                    <>
                      <button className="text-button link-all" onClick={() => save([folder])}>{t("link.downloadAll")}</button>
                      <span className="link-divider" aria-hidden />
                    </>
                  )}
                  <div className="segmented layout-toggle" role="radiogroup" aria-label={t("view.layout")}>
                    {([["view.list", "list", !grid, 19], ["view.grid", "grid", grid, 20]] as const).map(([label, icon, on, size]) => (
                      <button key={icon} className={`segment${on ? " on" : ""}`} role="radio" aria-checked={on} aria-label={t(label)} data-tip={t(label)} onClick={() => choose(icon === "grid")}>
                        {on && <Icon name="check" size={16} />}
                        <Icon name={icon} size={size} />
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            </ViewTop>
            <ViewList>
              {said && <p className="link-said" role="alert">{t("toast.failed", { message: said })}</p>}
              {leftOut > 0 && <p className="link-said" role="status">{t("toast.zipLeftOut", { count: leftOut })}</p>}
              {files === null ? <div className="muted pad">{t("app.loading")}</div>
                : files.length === 0 ? <div className="empty"><div className="empty-art" aria-hidden /><h2>{t("link.empty")}</h2></div>
                : grid ? (
                  <>
                    <div className="sort-row">{sorted("name", t("column.name"))}{sorted("modifiedTime", t("column.modified"))}</div>
                    <Tiles files={files} picked={picked} use={use} />
                  </>
                ) : (
                  <Rows files={files} picked={picked} use={use} name={sorted("name", t("column.name"))} modified={sorted("modifiedTime", t("column.modified"))} sort={sort}
                    sorting={<LinkSortButton sort={sort} onSort={setSort} />} />
                )}
              {files !== null && files.length > 0 && <ListEnd more={more} />}
            </ViewList>
          </div>
        </main>
      </div>
      {opened && <LinkFile key={opened.id} file={opened} stepped={stepped} onClose={() => setOpened(null)} previous={step(-1)} next={step(1)} />}
      {asking}
    </>
  );
}

type Use = { press: (file: DriveFile, event: MouseEvent) => void; open: (file: DriveFile) => void; save: (file: DriveFile) => void };
type Listed = { files: DriveFile[]; picked: Set<string>; use: Use };

/** What the mouse and the keyboard do with an item. */
const used = (file: DriveFile, use: Use) => ({
  tabIndex: 0,
  onClick: (event: MouseEvent) => use.press(file, event),
  onDoubleClick: () => use.open(file),
  onKeyDown: (event: KeyboardEvent) => {
    if (event.key === "Enter" && event.target === event.currentTarget) (event.preventDefault(), use.open(file));
  },
});
const said = (file: DriveFile) => [file.name, kindName(shownKind(file)), file.mimeType === SHORTCUT && t("type.shortcuts")].filter(Boolean).join(", ");
const ItemIcon = ({ file }: { file: DriveFile }) => <KindIcon kind={shownKind(file)} color={file.folderColorRgb} shortcut={file.mimeType === SHORTCUT} />;

/** A line's download: its mark alone, and in a wide list the word beside it under the pointer. */
function SaveButton({ file, use }: { file: DriveFile; use: Use }) {
  if (file.capabilities?.canDownload !== true) return null;
  return (
    <button className="icon-button small link-save" aria-label={t("row.download")} data-tip-place="above" onClick={(event) => (event.stopPropagation(), use.save(file))} onDoubleClick={(event) => event.stopPropagation()}>
      <Icon name="download" size={18} />
      <span className="link-save-word" aria-hidden>{t("row.download")}</span>
    </button>
  );
}

/** The order's button at the head's end: by name or date, which way, and where folders go. */
function LinkSortButton({ sort, onSort }: { sort: LinkedSort; onSort: (sort: LinkedSort) => void }) {
  const [at, setAt] = useState<{ end: number; y: number } | null>(null);
  const dates = sort.key !== "name";
  const items: MenuItem[] = [
    { label: t("sort.by"), heading: true },
    ...sortsInOrder(["name", "modifiedTime"]).map((key) => ({
      label: t(key === "name" ? "sort.name" : "sort.modified"), checked: sort.key === key, onSelect: () => onSort({ ...sort, key, descending: sort.key === key ? sort.descending : key !== "name" }),
    })),
    "separator",
    { label: t("sort.direction"), heading: true },
    { label: t(dates ? "sort.descendingDate" : "sort.ascending"), checked: sort.descending === dates, onSelect: () => onSort({ ...sort, descending: dates }) },
    { label: t(dates ? "sort.ascendingDate" : "sort.descending"), checked: sort.descending !== dates, onSelect: () => onSort({ ...sort, descending: !dates }) },
    "separator",
    { label: t("sort.folders"), heading: true },
    { label: t("sort.foldersOnTop"), checked: sort.foldersFirst, onSelect: () => onSort({ ...sort, foldersFirst: true }) },
    { label: t("sort.foldersMixed"), checked: !sort.foldersFirst, onSelect: () => onSort({ ...sort, foldersFirst: false }) },
  ];
  return (
    <>
      <button
        className="icon-button small sort-button" aria-label={t("sort.options")} aria-haspopup="menu"
        onClick={(event) => {
          const box = event.currentTarget.getBoundingClientRect();
          setAt({ end: endOf(box), y: box.bottom + 4 });
        }}
      >
        <Icon name="sortLines" size={18} />
        <span className="sort-word" aria-hidden>{t("sort.button")}</span>
      </button>
      {at && <PageMenu items={items} end={at.end} y={at.y} onClose={() => setAt(null)} className="sort-menu" label={t("sort.options")} />}
    </>
  );
}

function Rows({ files, picked, use, name, modified, sort, sorting }: Listed & { name: ReactNode; modified: ReactNode; sort: LinkedSort; sorting: ReactNode }) {
  const box = useRef<HTMLDivElement>(null);
  const fit = useFit(box, COLUMNS, "modified", "list");
  const way = sort.descending ? "descending" : "ascending";
  return (
    <div className={`file-table${fit.wide ? " wide" : ""}`} role="grid" aria-label={t("list.items")} aria-multiselectable ref={box} style={{ ["--grid" as string]: gridOf(fit) }}>
      <div className="file-row file-head" role="row">
        <div className="cell name" role="columnheader" aria-sort={sort.key === "name" ? way : undefined}>{name}</div>
        {fit.columns.map((column) => (
          <div key={column} className={`cell col-${column}`} role="columnheader" aria-sort={column === "modified" && sort.key === "modifiedTime" ? way : undefined}>{column === "modified" ? modified : t("column.size")}</div>
        ))}
        <div className="cell actions">{sorting}</div>
      </div>
      {files.map((file) => (
        <div key={file.id} role="row" aria-selected={picked.has(file.id)} className={`file-row${picked.has(file.id) ? " selected" : ""}`} data-id={file.id} {...used(file, use)}>
          <div className="cell name" role="gridcell" aria-label={said(file)}>
            <span className="icon-hover"><ItemIcon file={file} /></span>
            <span className="file-name" data-tip={file.name}>{file.name}</span>
          </div>
          {fit.columns.map((column) => (
            <div key={column} className={`cell col-${column}`} role="gridcell">
              {file.mimeType === SHORTCUT ? "" : column === "modified" ? formatWhen(file.modifiedTime) : formatSize(file.size)}
            </div>
          ))}
          <div className="cell actions" role="gridcell"><SaveButton file={file} use={use} /></div>
        </div>
      ))}
    </div>
  );
}

function Tiles({ files, picked, use }: Listed) {
  const [folders, others] = useMemo(() => [files.filter(opensFolder), files.filter((file) => !opensFolder(file))], [files]);
  const tile = (file: DriveFile, short: boolean) => (
    <div key={file.id} role="gridcell" aria-label={said(file)} aria-selected={picked.has(file.id)} className={`tile${short ? " folder-tile" : ""}${picked.has(file.id) ? " selected" : ""}`} data-id={file.id} {...used(file, use)}>
      <div className="tile-head">
        <ItemIcon file={file} />
        <span className="tile-name" data-tip={file.name}>{file.name}</span>
        <SaveButton file={file} use={use} />
      </div>
      {!short && <div className="tile-body"><Picture file={file} /></div>}
    </div>
  );
  return (
    <div className="file-grid" role="grid" aria-label={t("list.items")} aria-multiselectable>
      {folders.length > 0 && <div className="tile-row" role="row">{folders.map((file) => tile(file, true))}</div>}
      {folders.length > 0 && others.length > 0 && <div className="grid-break" aria-hidden />}
      <div className="tile-row" role="row">{others.map((file) => tile(file, false))}</div>
    </div>
  );
}

/** A file's small picture where the drive has one, or its kind's icon: none is drawn here for it, as none could be kept. */
function Picture({ file }: { file: DriveFile }) {
  const [gone, setGone] = useState(false);
  if (!file.hasThumbnail || !file.thumbnailLink || gone) return <KindIcon kind={shownKind(file)} size={64} />;
  return <img className="thumbnail" src={serverPath(new URL(file.thumbnailLink, window.location.origin).pathname)} alt="" loading="lazy" decoding="async" draggable={false} onError={() => setGone(true)} />;
}
