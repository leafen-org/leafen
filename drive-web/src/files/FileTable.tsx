// The items of a list: rows with their columns, or tiles in a grid; selecting
// with a click, ⌘/Ctrl and Shift, opening with a double click, and, where there
// is room, each row's buttons when pointed at.
import { Fragment, memo, useEffect, useMemo, useRef, useState, type DragEvent, type MouseEvent, type ReactNode } from "react";
import { joinSentences } from "@leafen/shared-web/sentenceGap";
import { startOf } from "@leafen/shared-web/readingSides";
import { SHORTCUT, type DriveFile, type SharedDrive } from "../api";
import { kindName, shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon, rowMarkSize } from "../icons";
import { setListed } from "../preview/store";
import { keyed } from "../shell/Tips";
import { useDrive } from "../state";
import type { RowAction } from "./actions";
import { isNamedOnly, NamedOnly } from "./NamedOnly";
import { gridOf, useFit, type Column } from "./columns";
import { cell, placeOf, type PlaceUse, type Told } from "./cells";
import { cellSaid, moreTip } from "./cellSaid";
import { OnDevice } from "../offline/OfflineStatus";
import { usePagesMade } from "./officePages";
import { useDrawnRows } from "./drawnRows";
import { useDoubleClick } from "./doubleClick";
import { BrokenShortcut, brokenOf, likeFolder } from "./shortcuts";
import { SortArrow } from "./SortArrow";
import { HoverCard } from "./HoverCard";
import { usePathFlyout } from "./PathFlyout";
import { goToPlace } from "./wayTo";
import { Thumbnail } from "./Thumbnail";
import { appPlaceOf } from "./appPlaces";
import "./files.css";
import { FileLabels, useLabelled } from "../labels/chips";
import { saidLabels } from "../labels/labelsApi";

export type TableProps = {
  files: DriveFile[];
  columns: Column[];
  layout: "list" | "grid";
  selected: Set<string>;
  onSelect: (file: DriveFile, event: MouseEvent) => void;
  onOpen: (file: DriveFile) => void;
  onMenu: (file: DriveFile, x: number, y: number) => void;
  onAction: (action: RowAction, file: DriveFile) => void;
  header?: ReactNode;
  reason?: (file: DriveFile) => string;
  location?: (file: DriveFile) => string;
  /** The owner shown, where it is not a person's: a shared drive's items show the drive, or "" for none (a dash). */
  owner?: (file: DriveFile) => string | undefined;
  /** The drive whose picture goes before that owner: a shared drive's trash shows it. */
  ownerFace?: (file: DriveFile) => SharedDrive | undefined;
  /** Dates stand alone in a wide list too, as in a search: in the others who changed an item last follows its date there. */
  datesAlone?: boolean;
  /** Items in a shared drive marked after their names, in every list but a folder's own; "alone" where that they are shared goes without saying. */
  markDrives?: boolean | "alone";
  /** Items dropped on a folder of the list: their IDs. */
  onDropOnto?: (folder: DriveFile, ids: string[]) => void;
  /** The computer's files and folders dropped on a folder of the list. */
  onFilesOnto?: (folder: DriveFile, data: DataTransfer) => void;
  /** The folder of the list the computer's files are dragged over, null as they leave it. */
  onFilesOver?: (folder: DriveFile | null) => void;
  /** Whether pointing at an item's icon shows its card. */
  hoverCards?: boolean;
  /** No quick buttons on a row: the trash's and the spam's items have none. */
  quiet?: boolean;
  /** Rows with no buttons and no column for them: the storage list's. */
  bare?: boolean;
  /** The date group each item falls in, for a list cut into groups, as Recent, Shared with me and Trash. */
  group?: (file: DriveFile) => string;
  /** The item the keyboard is on, which arrows with ⌘ move apart from the pick. */
  cursor?: string | null;
  /** The column a narrow list keeps beside the name; with none, all show. */
  main?: Column;
  /** The order the columns are kept in as the list narrows, the first longest, when not from the last on. */
  keep?: Column[];
  /** The column the list goes by, and the heads that order it: each turns the order around, or takes it. */
  sorted?: { column: Column | "name" | null; descending: boolean; by: (Column | "name")[]; onSort: (column: Column | "name") => void };
  /** What stands at the end of the head: the button with every order. */
  headEnd?: ReactNode;
  /** The item whose card the keyboard asked for (⌥→), and that it was closed. */
  card?: string | null;
  onCardClosed?: () => void;
};

/** The drag type the drive's own items travel as. */
export const DRAG_TYPE = "application/x-leafen-drive-items";

const columnTitle: Record<Column, Parameters<typeof t>[0]> = {
  owner: "column.owner",
  modified: "column.modified",
  changed: "sort.modifiedByMe",
  size: "column.size",
  sharedBy: "column.sharedBy",
  sharedDate: "column.sharedDate",
  reason: "column.reason",
  location: "column.location",
  origin: "column.origin",
  opened: "sort.opened",
  trashed: "column.trashed",
  recency: "column.recency",
  used: "column.used",
  activity: "nav.activity",
};

const sortSaid = (sorted: TableProps["sorted"], column: Column | "name") => (sorted?.column !== column ? undefined : sorted.descending ? "descending" : "ascending");

function HeadName({ column, sorted, children }: { column: Column | "name"; sorted: TableProps["sorted"]; children: ReactNode }) {
  if (!sorted?.by.includes(column)) return <>{children}</>;
  const on = sorted.column === column;
  return (
    <button className={`column-sort${on ? " on" : ""}`} onClick={() => sorted.onSort(column)}>
      {children}
      {on && <SortArrow descending={sorted.descending} />}
    </button>
  );
}

/** What a head that orders the list does when pressed, as its tip says: "정렬, 내림차순", "정렬, 새로운 항목순". */
function headTip(sorted: TableProps["sorted"], column: Column | "name"): string | undefined {
  if (!sorted?.by.includes(column)) return undefined;
  const descending = sorted.column === column ? !sorted.descending : column !== "name";
  const dates = !["name", "owner", "size", "used", "sharedBy", "reason", "location"].includes(column);
  return t("sort.tip", { how: t(dates ? (descending ? "sort.descendingDate" : "sort.ascendingDate") : descending ? "sort.descending" : "sort.ascending") });
}

/** An item as its name's tip says it: its name and kind, "plan.docx Word 파일 바로가기". */
const nameTip = (file: DriveFile) => joinSentences([file.name, kindName(shownKind(file)), file.mimeType === SHORTCUT && t("kind.shortcut")]);

/** The middle of an item's icon, where its card is put beside. */
const middleOf = (icon: HTMLElement) => {
  const rect = icon.getBoundingClientRect();
  return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 };
};

export function FileTable(props: TableProps) {
  const { about } = useDrive();
  const { files, layout, selected, cursor, onCardClosed, sorted } = props;
  const [target, setTarget] = useState<string | null>(null);
  const [card, setCard] = useState<{ file: DriveFile; x: number; y: number; keyed?: boolean } | null>(null);
  const timer = useRef<number>(0);
  const box = useRef<HTMLDivElement>(null);
  const fit = useFit(box, props.columns, props.main, layout, props.keep, useLabelled(files));
  const { columns } = fit;
  // The preview's arrows go through what the list shows.
  useEffect(() => setListed(files), [files]);
  usePagesMade(files);
  // ⌥→ shows the card of the item the keyboard is on, beside its icon, with the keyboard in
  // it, until Esc or a click outside it; the keyboard goes back to the item.
  const cardId = props.card;
  useEffect(() => {
    const file = cardId ? files.find((item) => item.id === cardId) : undefined;
    const icon = file && box.current?.querySelector<HTMLElement>(`[data-id="${CSS.escape(file.id)}"] .icon-hover`);
    if (!file || !icon) return;
    setCard({ file, ...middleOf(icon), keyed: true });
    const away = (event: Event) => {
      if (!(event.target as HTMLElement).closest?.(".hover-card")) (setCard(null), onCardClosed?.());
    };
    const later = window.setTimeout(() => window.addEventListener("mousedown", away));
    return () => (window.clearTimeout(later), window.removeEventListener("mousedown", away));
    // Only a new ask opens it: the list changing under it (its star) keeps it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cardId, onCardClosed]);
  const closeKeyed = () => {
    const id = card?.file.id;
    setCard(null);
    onCardClosed?.();
    if (id) box.current?.querySelector<HTMLElement>(`[data-id="${CSS.escape(id)}"]`)?.focus();
  };
  // What an item does when it's used, the same for every one however often the list is drawn: only the items that changed are drawn again.
  const now = useRef(props);
  now.current = props;
  const { point: placePoint, leave: placeLeave, flyout } = usePathFlyout(about.rootFolderId);
  const use = useMemo<Use>(() => ({
    select: (file, event) => now.current.onSelect(file, event),
    // A folder seen by its name alone doesn't open: its row says how to get in.
    open: (file) => void (isNamedOnly(file) || now.current.onOpen(file)),
    menu: (file, x, y) => now.current.onMenu(file, x, y),
    context: (file, event) => {
      event.preventDefault();
      if (!now.current.selected.has(file.id)) now.current.onSelect(file, event);
      now.current.onMenu(file, event.clientX, event.clientY);
    },
    more: (file) => (event) => {
      event.stopPropagation();
      if (!now.current.selected.has(file.id)) now.current.onSelect(file, event);
      // Hung from the button's foot at its start: on from it where the window has room, else ending there.
      ((box) => now.current.onMenu(file, startOf(box), box.bottom))(event.currentTarget.getBoundingClientRect());
    },
    act: (action, file) => now.current.onAction(action, file),
    dragStart: (file, event) => {
      const { selected } = now.current;
      const ids = selected.has(file.id) ? [...selected] : [file.id];
      event.dataTransfer.setData(DRAG_TYPE, JSON.stringify(ids));
      event.dataTransfer.effectAllowed = "move";
    },
    dragOver: (file, event) => {
      const files = event.dataTransfer.types.includes("Files") && now.current.onFilesOnto;
      if (!isFolder(file) || !files && (!now.current.onDropOnto || !event.dataTransfer.types.includes(DRAG_TYPE))) return;
      event.preventDefault();
      event.stopPropagation();
      setTarget(file.id);
      if (files) now.current.onFilesOver?.(file);
    },
    dragLeave: (file) => {
      setTarget((over) => (over === file.id ? null : over));
      now.current.onFilesOver?.(null);
    },
    drop: (file, event) => {
      setTarget(null);
      now.current.onFilesOver?.(null);
      const raw = event.dataTransfer.getData(DRAG_TYPE);
      if (isFolder(file) && !raw && event.dataTransfer.types.includes("Files") && now.current.onFilesOnto) {
        event.preventDefault();
        event.stopPropagation();
        return now.current.onFilesOnto(file, event.dataTransfer);
      }
      if (!isFolder(file) || !now.current.onDropOnto || !raw) return;
      event.preventDefault();
      event.stopPropagation();
      const ids = (JSON.parse(raw) as string[]).filter((id) => id !== file.id);
      if (ids.length) now.current.onDropOnto(file, ids);
    },
    point: (file, event) => {
      if (!now.current.hoverCards) return;
      const at = middleOf(event.currentTarget as HTMLElement);
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setCard({ file, ...at }), 600);
    },
    // The card stays a moment after the pointer leaves the icon, so it can be reached.
    leave: () => {
      if (!now.current.hoverCards) return;
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setCard(null), 300);
    },
    placePoint, placeLeave,
    placeGo: (file) => goToPlace(file, about.rootFolderId),
  }), [placePoint, placeLeave, about.rootFolderId]);
  // The keyboard comes into the list at one item: the one it was on, a picked one, or the first.
  const stop = files.some((file) => file.id === cursor) ? cursor : (files.find((file) => selected.has(file.id)) ?? files[0])?.id;
  const twice = useDoubleClick(() => now.current.files, (file) => use.open(file));
  // A window's rows first, the rest a slice a frame after (drawnRows.ts); the keyboard's, the pick's and the card's at once.
  const drawn = useDrawnRows(files, (file) => selected.has(file.id) || file.id === cursor || file.id === stop || file.id === cardId);
  const state = (file: DriveFile): ItemState => ({
    stop: file.id === stop,
    selected: selected.has(file.id),
    cursor: cursor === file.id && !selected.has(file.id),
    over: target === file.id,
  });
  // The card shows the item as the list has it now, so its star follows a click on it.
  const carded = card && (files.find((file) => file.id === card.file.id) ?? card.file);
  const hoverCard = card && carded && (
    <HoverCard file={carded} at={card} keyed={card.keyed} pictured={layout !== "grid"} onStar={() => props.onAction("star", carded)} onClose={closeKeyed}
      onEnter={() => window.clearTimeout(timer.current)} onLeave={() => card.keyed || setCard(null)} />
  );
  if (layout === "grid") {
    // Folders are short tiles in rows of their own while they come before
    // the files; among the files they are as tall.
    const apart = !props.group && !files.some((file, index) => index > 0 && likeFolder(file) && !likeFolder(files[index - 1]));
    const short = (file: DriveFile) => apart && likeFolder(file);
    // What is cut apart on the page — a date's items, the folders, the files — is a row to who can't see it.
    const rows: { head?: string; break?: boolean; files: DriveFile[] }[] = [];
    drawn.forEach((file, index) => {
      const head = props.group?.(file);
      const apartHere = index > 0 && !short(file) && short(drawn[index - 1]);
      if (index === 0 || apartHere || (props.group && props.group(drawn[index - 1]) !== head)) rows.push({ head, break: apartHere, files: [] });
      rows[rows.length - 1].files.push(file);
    });
    return (
      <div className="file-grid" role="grid" aria-label={t("list.items")} aria-multiselectable ref={box} {...twice}>
        {rows.map((row, index) => (
          <Fragment key={index}>
            {row.head !== undefined && (
              <div className="grid-group" role="row">
                <span role="gridcell">{row.head}</span>
              </div>
            )}
            {row.break && <div className="grid-break" aria-hidden />}
            <div className="tile-row" role="row">
              {row.files.map((file) => (
                <Tile key={file.id} file={file} short={short(file)} use={use} {...state(file)} />
              ))}
            </div>
          </Fragment>
        ))}
        {hoverCard}
      </div>
    );
  }
  return (
    <div className={`file-table${fit.wide ? " wide" : ""}`} role="grid" aria-label={t("list.items")} aria-multiselectable ref={box} {...twice}
      style={{ ["--grid" as string]: gridOf(fit, props.bare) }}>
      <div className="file-row file-head" role="row">
        <div className="cell name" role="columnheader" aria-sort={sortSaid(sorted, "name")} data-tip={headTip(sorted, "name")}>
          <HeadName column="name" sorted={sorted}>{t("column.name")}</HeadName>
        </div>
        {columns.map((column) => (
          <div key={column} className={`cell col-${column}`} role="columnheader" aria-sort={sortSaid(sorted, column)} data-tip={headTip(sorted, column)}>
            <HeadName column={column} sorted={sorted}>{t(columnTitle[column])}</HeadName>
          </div>
        ))}
        {!props.bare && <div className="cell actions">{props.headEnd}</div>}
      </div>
      {drawn.map((file, index) => (
        <Fragment key={file.id}>
          {props.group && (index === 0 || props.group(drawn[index - 1]) !== props.group(file)) && (
            <div className="file-group" role="row">
              <div role="gridcell">{props.group(file)}</div>
            </div>
          )}
          <Row file={file} use={use} {...state(file)} columns={columns.join(" ")} quiet={props.quiet} bare={props.bare} inDrive={file.driveId && !appPlaceOf(file) ? props.markDrives : false}
            owner={columns.includes("owner") ? props.owner?.(file) : undefined} face={columns.includes("owner") ? props.ownerFace?.(file) : undefined} more={fit.wide && !props.datesAlone}
            reason={columns.includes("reason") ? props.reason?.(file) : undefined}
            location={columns.includes("location") || columns.includes("origin") ? props.location?.(file) : undefined} place={placeOf(file, about.rootFolderId)} />
        </Fragment>
      ))}
      {hoverCard}
      {flyout}
    </div>
  );
}

const isFolder = (file: DriveFile) => file.mimeType.endsWith(".folder");

/** What an item of the list does when it's used. */
type Use = {
  select: (file: DriveFile, event: MouseEvent) => void;
  open: (file: DriveFile) => void;
  menu: (file: DriveFile, x: number, y: number) => void;
  context: (file: DriveFile, event: MouseEvent) => void;
  more: (file: DriveFile) => (event: MouseEvent) => void;
  act: (action: RowAction, file: DriveFile) => void;
  dragStart: (file: DriveFile, event: DragEvent) => void;
  dragOver: (file: DriveFile, event: DragEvent) => void;
  dragLeave: (file: DriveFile) => void;
  drop: (file: DriveFile, event: DragEvent) => void;
  point: (file: DriveFile, event: MouseEvent) => void;
  leave: () => void;
} & PlaceUse;

type ItemState = { selected: boolean; cursor: boolean; over: boolean; stop: boolean };

const marks = ({ selected, cursor, over }: ItemState) => `${selected ? " selected" : ""}${cursor ? " cursor" : ""}${over ? " drop-target" : ""}`;

const draggable = (file: DriveFile, use: Use) => ({
  draggable: file.capabilities?.canMoveItemWithinDrive !== false,
  onDragStart: (event: DragEvent) => use.dragStart(file, event),
  onDragOver: (event: DragEvent) => use.dragOver(file, event),
  onDragLeave: () => use.dragLeave(file),
  onDrop: (event: DragEvent) => use.drop(file, event),
  onClick: (event: MouseEvent) => use.select(file, event),
  onContextMenu: (event: MouseEvent) => use.context(file, event),
});

/** An item as it is read out: its name and its kind, and what its marks say. */
const saidOf = (file: DriveFile, inDrive: TableProps["markDrives"] = false) =>
  [
    file.name,
    kindName(shownKind(file)),
    file.mimeType === SHORTCUT && t("type.shortcuts"),
    brokenOf(file) && t("row.unavailable"),
    saidLabels(file),
    file.starred && t("nav.starred"),
    inDrive && t("row.inSharedDrive"),
    file.shared && inDrive !== "alone" && t("row.shared"),
    file.contentRestrictions?.some((restriction) => restriction.readOnly) && t("keep.lockedMark"),
  ]
    .filter(Boolean)
    .join(", ");

/** Why a broken shortcut doesn't open and what to do, null for any other item. */
const whyBroken = (file: DriveFile, use: Use) => {
  const broken = brokenOf(file);
  return broken && <BrokenShortcut file={file} broken={broken} onDelete={(item) => use.act("trash", item)} onAsk={(item) => use.act("ask", item)} />;
};

const Tile = memo(function Tile({ file, short, use, ...state }: { file: DriveFile; short: boolean; use: Use } & ItemState) {
  const broken = whyBroken(file, use);
  return (
    <div
      role="gridcell"
      tabIndex={state.stop ? 0 : -1}
      aria-label={saidOf(file)}
      aria-selected={state.selected}
      className={`tile${short ? " folder-tile" : ""}${broken ? " broken" : ""}${isNamedOnly(file) ? " named" : ""}${marks(state)}`}
      data-id={file.id}
      {...draggable(file, use)}
    >
      <div className="tile-head">
        <span className="icon-hover" onMouseEnter={(event) => use.point(file, event)} onMouseLeave={use.leave}>
          <KindIcon kind={shownKind(file)} color={file.folderColorRgb} shared={file.shared} limited={file.inheritedPermissionsDisabled}
            shortcut={file.mimeType.endsWith(".shortcut")} />
        </span>
        <span className="tile-name" data-tip={nameTip(file)}>
          {file.name}
        </span>
        <OnDevice file={file} />
        <button className="icon-button small" tabIndex={state.stop ? 0 : -1} aria-label={moreTip()} data-tip={moreTip()} aria-haspopup="menu" onClick={use.more(file)}>
          <Icon name="more" size={18} />
        </button>
      </div>
      {!short && <div className="tile-body">{broken ? <div className="tile-broken">{broken}</div> : <Thumbnail file={file} size={64} />}{file.labelInfo && <span className="tile-labels"><FileLabels file={file} /></span>}</div>}
    </div>
  );
});

type RowProps = { file: DriveFile; use: Use; columns: string; quiet?: boolean; bare?: boolean; inDrive?: TableProps["markDrives"] } & Told & ItemState;

const Row = memo(function Row({ file, use, columns, quiet, bare, inDrive, owner, face, more, reason, location, place, ...state }: RowProps) {
  const button = (action: RowAction) => (event: MouseEvent) => (event.stopPropagation(), use.act(action, file));
  const broken = whyBroken(file, use);
  // None in a window too narrow for any: no words make no column, not one without a name.
  const shown = columns.split(" ").filter(Boolean) as Column[];
  const named = isNamedOnly(file);
  // Of an app's file only what reads it stands at its row's end.
  const apps = appPlaceOf(file) !== undefined;
  return (
    <div
      role="row"
      tabIndex={state.stop ? 0 : -1}
      aria-selected={state.selected}
      className={`file-row${broken ? " broken" : ""}${named ? " named" : ""}${marks(state)}`}
      data-id={file.id}
      {...draggable(file, use)}
    >
      <div className="cell name" role="gridcell" aria-label={saidOf(file, inDrive)}>
        <span className="icon-hover" onMouseEnter={(event) => use.point(file, event)} onMouseLeave={use.leave}>
          <KindIcon kind={shownKind(file)} size={rowMarkSize(shownKind(file))} color={file.folderColorRgb} shared={file.shared && inDrive !== "alone"}
            limited={file.inheritedPermissionsDisabled} shortcut={file.mimeType.endsWith(".shortcut")} />
        </span>
        <span className="file-name" dir="auto" data-tip={nameTip(file)}>{file.name}</span>
        {file.labelInfo && <FileLabels file={file} />}
        {file.starred && <Icon name="star" size={16} filled label={t("nav.starred")} />}
        {inDrive && <span className="row-mark" data-tip={t("row.sharedDriveMark")}><Icon name="sharedDrive" size={16} label={t("row.sharedDriveMark")} /></span>}
        {file.shared && inDrive !== "alone" && !isFolder(file) && <span className="row-mark" data-tip={t("row.shared")}><Icon name="people" size={16} label={t("row.shared")} /></span>}
        {file.contentRestrictions?.some((restriction) => restriction.readOnly) && <Icon name="lock" size={14} label={t("keep.lockedMark")} />}
        <OnDevice file={file} />
      </div>
      {broken || named ? (
        <div className={broken ? "cell broken-note" : "cell named-cell"} role="gridcell">
          {broken ?? <NamedOnly onAsk={() => use.act("ask", file)} />}
        </div>
      ) : (
        shown.map((column) => (
          <div key={column} className={`cell col-${column}`} role="gridcell" aria-label={cellSaid(column, file)}>
            {cell(column, file, { owner, face, more, reason, location, place }, use)}
          </div>
        ))
      )}
      {!bare && <div className="cell actions" role="gridcell">
        <span className="hover-actions" hidden={quiet || broken !== null || named}>
          {!apps && <button className="icon-button small" tabIndex={-1} {...keyed(t("row.share"), "⌥⌘A")} data-tip-place="above" onClick={button("share")}>
            <Icon name="share" size={18} />
          </button>}
          {file.capabilities?.canDownload !== false && (
            <button className="icon-button small" tabIndex={-1} aria-label={t("row.download")} data-tip-place="above" onClick={button("download")}>
              <Icon name="download" size={18} />
            </button>
          )}
          {!apps && <><button className="icon-button small" tabIndex={-1} {...keyed(t("row.rename"), "⌥⌘E")} data-tip-place="above" disabled={file.capabilities?.canRename === false} onClick={button("rename")}>
            <Icon name="edit" size={18} />
          </button>
          <button className="icon-button small" tabIndex={-1} {...keyed(t(file.starred ? "row.unstar" : "row.star"), "⌥⌘S")} data-tip-place="above" onClick={button("star")}>
            <Icon name="star" size={18} filled={file.starred} />
          </button></>}
        </span>
        <button className="icon-button small" tabIndex={state.stop ? 0 : -1} aria-label={moreTip()} data-tip={moreTip()} data-tip-place="above" aria-haspopup="menu" onClick={use.more(file)}>
          <Icon name="more" size={18} />
        </button>
      </div>}
    </div>
  );
});
