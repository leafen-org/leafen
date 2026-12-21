// The items of a list: rows with the original's columns, or tiles in a
// grid; selecting with a click, ⌘/Ctrl and Shift, opening with a double
// click, and, where there is room, each row's buttons when pointed at.
import { Fragment, memo, useEffect, useMemo, useRef, useState, type DragEvent, type MouseEvent, type ReactNode } from "react";
import { SHORTCUT, type DriveFile, type DriveUser, type SharedDrive } from "../api";
import { DriveFace } from "../drives/DriveFace";
import { formatSize, formatWhen, initials, kindName, ownerName, shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon, rowMarkSize } from "../icons";
import { setListed } from "../preview/store";
import { tipWith } from "../shell/Tips";
import { useDrive } from "../state";
import type { RowAction } from "./actions";
import { isNamedOnly, NamedOnly } from "./NamedOnly";
import { gridOf, useFit, type Column } from "./columns";
import { cellSaid, moreTip } from "./cellSaid";
import { OnDevice } from "../offline/OfflineStatus";
import { recency } from "./dateGroups";
import { usePagesMade } from "./officePages";
import { useDrawnRows } from "./drawnRows";
import { useDoubleClick } from "./doubleClick";
import { BrokenShortcut, brokenOf, likeFolder } from "./shortcuts";
import { SortArrow } from "./SortArrow";
import { HoverCard } from "./HoverCard";
import { Thumbnail } from "./Thumbnail";
import "./files.css";
import { FileLabels } from "../labels/chips";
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
  /** The drive whose picture goes before that owner, as the original's trash of a shared drive shows it. */
  ownerFace?: (file: DriveFile) => SharedDrive | undefined;
  /** Who changed each last, after its date: a shared drive's list, which has no owners, as the original's. */
  whoModified?: boolean;
  /** Items in a shared drive marked after their names, as the original's search and Home mark them. */
  markDrives?: boolean;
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
  /** Rows with no buttons and no column for them, as the original's storage list. */
  bare?: boolean;
  /** The date group each item falls in, for a list cut into groups as the original's Recent, Shared with me and Trash. */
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

/** What an item is in, as its location's icon says: My Drive or a shared drive itself, nothing the person sees, or a folder. */
type Place = "drive" | "sharedDrive" | "people" | "folder";
const placeOf = (file: DriveFile, rootId: string): Place => {
  const parent = file.parents?.[0];
  return parent === rootId ? "drive" : !parent ? "people" : parent === file.driveId ? "sharedDrive" : "folder";
};

type Told = { owner?: string; face?: SharedDrive; who?: boolean; reason?: string; location?: string; place?: Place };

function cell(column: Column, file: DriveFile, told: Told): ReactNode {
  // A shortcut has no owner, date or size to show of its own — in the trash not even when it went in, as the original's.
  if (file.mimeType === SHORTCUT && (column === "owner" || column === "modified" || column === "size" || column === "trashed")) return "";
  switch (column) {
    case "owner":
      if (told.owner === "") return t("size.none");
      if (told.owner === undefined) return <PersonCell person={file.owners?.[0]} name={ownerName(file)} />;
      return <>{told.face ? <DriveFace drive={told.face} size={24} round /> : <Icon name="sharedDrive" size={18} />} <span className="file-name">{told.owner}</span></>;
    case "modified":
      if (told.who && file.lastModifyingUser) return <span>{formatWhen(file.modifiedTime)} <span>{nameOf(file.lastModifyingUser)}</span></span>;
      return <span data-tip={file.lastModifyingUser ? `${formatWhen(file.modifiedTime)} ${nameOf(file.lastModifyingUser)}` : undefined}>{formatWhen(file.modifiedTime)}</span>;
    case "changed":
      return file.modifiedByMeTime ? formatWhen(file.modifiedByMeTime) : t("size.none");
    case "size":
      if (file.size === undefined) return t("size.none");
      return <span data-tip={t("tip.size", { size: formatSize(file.size), used: formatSize(file.quotaBytesUsed ?? file.size) })}>{formatSize(file.size)}</span>;
    case "sharedBy":
      return <PersonCell person={file.sharingUser ?? file.owners?.[0]} name={nameOf(file.sharingUser ?? file.owners?.[0])} />;
    case "sharedDate":
      return formatWhen(file.sharedWithMeTime);
    case "opened":
      return file.viewedByMeTime ? formatWhen(file.viewedByMeTime) : t("size.none");
    case "reason":
      return told.reason ?? "";
    case "location":
    case "origin":
      return told.location ? <>{told.place === "folder" || !told.place ? <KindIcon kind="folder" size={18} /> : <Icon name={told.place} size={18} />} <span className="file-name">{told.location}</span></> : "";
    case "trashed":
      return formatWhen(file.trashedTime);
    case "used":
      return formatSize(file.quotaBytesUsed ?? file.size ?? "0");
    case "activity":
      return "";
    case "recency": {
      const when = recency(file);
      return when ? formatWhen(when) : t("size.none");
    }
  }
}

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
const nameTip = (file: DriveFile) => [file.name, kindName(shownKind(file)), file.mimeType === SHORTCUT && t("kind.shortcut")].filter(Boolean).join(" ");


/** A person by their round picture and their name, as the lists show one. */
export function PersonCell({ person, name }: { person?: DriveUser; name: string }) {
  if (!person) return null;
  return (
    <>
      <span className="avatar" aria-hidden>{initials(person.displayName || person.emailAddress)}</span>
      <span className="file-name" data-tip={name}>{name}</span>
    </>
  );
}

const nameOf = (person?: DriveUser) => (person?.me ? t("owner.me") : person?.displayName || person?.emailAddress || "");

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
  const fit = useFit(box, props.columns, props.main, layout, props.keep);
  const { columns } = fit;
  // The preview's arrows go through what the list shows.
  useEffect(() => setListed(files), [files]);
  usePagesMade(files);
  // ⌥→ shows the card of the item the keyboard is on, beside its icon, with the keyboard in it
  // as the original's, until Esc or a click outside it; the keyboard goes back to the item.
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
  const use = useMemo<Use>(() => ({
    select: (file, event) => now.current.onSelect(file, event),
    // A folder seen by its name alone doesn't open, as the original's: its row says how to get in.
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
      // Hung from the button's foot at its left, as the original's: to the right where the window has room, else ending there.
      const box = event.currentTarget.getBoundingClientRect();
      now.current.onMenu(file, box.left, box.bottom);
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
  }), []);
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
          <Row file={file} use={use} {...state(file)} columns={columns.join(" ")} quiet={props.quiet} bare={props.bare} inDrive={props.markDrives && Boolean(file.driveId)}
            owner={columns.includes("owner") ? props.owner?.(file) : undefined} face={columns.includes("owner") ? props.ownerFace?.(file) : undefined} who={props.whoModified}
            reason={columns.includes("reason") ? props.reason?.(file) : undefined}
            location={columns.includes("location") || columns.includes("origin") ? props.location?.(file) : undefined} place={placeOf(file, about.rootFolderId)} />
        </Fragment>
      ))}
      {hoverCard}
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
};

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
const saidOf = (file: DriveFile, inDrive = false) =>
  [
    file.name,
    kindName(shownKind(file)),
    file.mimeType === SHORTCUT && t("type.shortcuts"),
    saidLabels(file),
    inDrive && t("row.inSharedDrive"),
    file.shared && t("row.shared"),
    file.starred && t("nav.starred"),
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

type RowProps = { file: DriveFile; use: Use; columns: string; quiet?: boolean; bare?: boolean; inDrive?: boolean } & Told & ItemState;

const Row = memo(function Row({ file, use, columns, quiet, bare, inDrive, owner, face, who, reason, location, place, ...state }: RowProps) {
  const button = (action: RowAction) => (event: MouseEvent) => (event.stopPropagation(), use.act(action, file));
  const broken = whyBroken(file, use);
  // None in a window too narrow for any: no words make no column, not one without a name.
  const shown = columns.split(" ").filter(Boolean) as Column[];
  const named = isNamedOnly(file);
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
          <KindIcon kind={shownKind(file)} size={rowMarkSize(shownKind(file))} color={file.folderColorRgb} shared={file.shared}
            limited={file.inheritedPermissionsDisabled} shortcut={file.mimeType.endsWith(".shortcut")} />
        </span>
        <span className="file-name" dir="auto" data-tip={nameTip(file)}>{file.name}</span>
        {file.labelInfo && <FileLabels file={file} />}
        {inDrive && <span className="row-mark" data-tip={t("row.sharedDriveMark")}><Icon name="sharedDrive" size={16} label={t("row.sharedDriveMark")} /></span>}
        {file.shared && !isFolder(file) && <span className="row-mark" data-tip={t("row.shared")}><Icon name="people" size={16} label={t("row.shared")} /></span>}
        {file.starred && <Icon name="star" size={14} filled label={t("nav.starred")} />}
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
            {cell(column, file, { owner, face, who, reason, location, place })}
          </div>
        ))
      )}
      {!bare && <div className="cell actions" role="gridcell">
        <span className="hover-actions" hidden={quiet || broken !== null || named}>
          <button className="icon-button small" tabIndex={-1} aria-label={t("row.share")} data-tip={tipWith(t("row.share"), "⌥⌘A")} data-tip-place="above" onClick={button("share")}>
            <Icon name="share" size={18} />
          </button>
          {file.capabilities?.canDownload !== false && (
            <button className="icon-button small" tabIndex={-1} aria-label={t("row.download")} data-tip-place="above" onClick={button("download")}>
              <Icon name="download" size={18} />
            </button>
          )}
          <button className="icon-button small" tabIndex={-1} aria-label={t("row.rename")} data-tip={tipWith(t("row.rename"), "⌥⌘E")} data-tip-place="above" disabled={file.capabilities?.canRename === false} onClick={button("rename")}>
            <Icon name="edit" size={18} />
          </button>
          <button className="icon-button small" tabIndex={-1} aria-label={file.starred ? t("row.unstar") : t("row.star")}
            data-tip={tipWith(file.starred ? t("row.unstar") : t("row.star"), "⌥⌘S")} data-tip-place="above" onClick={button("star")}>
            <Icon name="star" size={18} filled={file.starred} />
          </button>
        </span>
        <button className="icon-button small" tabIndex={state.stop ? 0 : -1} aria-label={moreTip()} data-tip={moreTip()} data-tip-place="above" aria-haspopup="menu" onClick={use.more(file)}>
          <Icon name="more" size={18} />
        </button>
      </div>}
    </div>
  );
});
