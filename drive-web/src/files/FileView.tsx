// A list of items: My Drive, a folder, Recent, Starred, Shared with me, a
// search, an entrance's kind. Its head names it (a folder's path), its chips
// narrow it, its sort orders it; items are picked, opened, dropped in.
import { useEffect, useMemo, useRef, useState, type DragEvent, type ReactNode } from "react";
import { api, FOLDER, FOLDER_DEPTH, SHORTCUT, type DriveFile, type SharedDrive } from "../api";
import { DriveHead, MembersButton } from "../drives/DriveHead";
import { shownDrives } from "../drives/drivesShown";
import { t, type MessageKey } from "../i18n";
import { ApiError } from "../refusals";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { folderPath, go } from "../router";
import { DetailsButton } from "../shell/DetailsButton";
import { editedThing } from "../shownThings";
import { useDrive } from "../state";
import { useIntoWorkspaces } from "../views/workspaceDeeds";
import { useActions } from "./actions";
import { FolderPath, receivedTrail } from "./FolderPath";
import { fileMenu, shownKey } from "./fileMenu";
import type { Column } from "./columns";
import { DRAG_TYPE, FileTable } from "./FileTable";
import { columnsFor, keepSort, orderFor, queryFor, sortKeys, sortOf, timeColumns, type Sort, type SortKey, type Source } from "./listing";
import { ListEnd, usePages } from "./pages";
import { SetupCards } from "./SetupCards";
import { allCan, canPutAway, onlyTakenOut } from "./each";
import { useListKeys } from "./listKeys";
import { droppedFiles } from "./dropped";
import { DropHint } from "./fileDrop";
import { ChipBar } from "./SearchChips";
import { asksMore, parseSearch, searchAddress, wordsOf, writeSearch, type Search } from "./searchQuery";
import { SortButton, sortedBy, SortRow } from "./Sorting";
import { isNamedOnly } from "./NamedOnly";
import { letGoOfPick, stillToPick, usePicking } from "./picking";
import { useNames } from "./names";
import { dateGroup, recency } from "./dateGroups";
import { announce } from "../shell/announcing";
import { pointOf } from "../shell/pointOf";
import { useTabTitle } from "../shell/tabTitle";
import { tipWith } from "../shell/Tips";
import { LayoutToggle } from "./LayoutToggle";
import { edited, fileEdits, keptFiles, knowFolders, orderOf, ruleFor } from "./shown";
import { knownDrives, knownTrail, ruleOf } from "./listShown";
import { outOfReach, useHeard } from "./following";

export function FileView({ source, title, emptyTitle, emptyBody, setup = false }: {
  source: Source; title?: ReactNode; emptyTitle: MessageKey; emptyBody: MessageKey;
  setup?: boolean;
}) {
  const drive = useDrive();
  const { about, settings, layout, setDetailsOpen, tick, lost: lostHeard, uploadFiles, fail, notify, setCurrentDrive, setPlace, setClosedFolder, setDetailsTab, setDetailsPart } = drive;
  const actions = useActions();
  const [card, setCard] = useState<string | null>(null);
  const key = JSON.stringify(source);
  const search = source.kind === "search";
  const root = about.rootFolderId;
  // What narrows the list is in the address, so going back widens it again:
  // a search's own words, or the chips' over any other list.
  const asked = search ? source.text : (new URLSearchParams(window.location.search).get("q") ?? "");
  const chips = useMemo(() => ({ ...parseSearch(asked, root), ...(search ? {} : { words: "", title: undefined, place: undefined }) }), [asked, root, search]);
  const narrow = (next: Search) => {
    const text = writeSearch(next, root);
    go(search ? (text ? searchAddress(text) : "/drive/my-drive") : window.location.pathname + (text ? `?q=${encodeURIComponent(text)}` : ""));
  };
  const narrowing = asksMore(chips);
  const [sort, setSort] = useState<Sort>(() => sortOf(source, settings.foldersFirst));
  const reorder = (next: Sort) => (setSort(next), keepSort(source, next));
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const [trail, setTrail] = useState<DriveFile[]>([]);
  const [shared, setShared] = useState<SharedDrive | null>(null);
  const into = useIntoWorkspaces();
  const [dropping, setDropping] = useState(false);
  // The folder row the computer's files are dragged over, which they would go into.
  const [filesOver, setFilesOver] = useState<DriveFile | null>(null);
  const [band, setBand] = useState<{ x: number; y: number; w: number; h: number } | null>(null);
  const banded = useRef(false);
  const area = useRef<HTMLDivElement>(null);

  useEffect(() => setSort(sortOf(source, settings.foldersFirst)), [key, settings.foldersFirst]); // eslint-disable-line react-hooks/exhaustive-deps

  // A folder in the trash, as one it is shared with opens it: what it holds went in with it, and shows.
  const inTrash = source.kind === "folder" && trail[trail.length - 1]?.id === source.id && trail[trail.length - 1]?.trashed === true;
  const query = queryFor(source, chips, inTrash);
  const order = orderFor(source, sort);
  const listKey = `${query}\n${order}`;
  // What the list holds and in what order, so what is done to an item shows in it before the server says so.
  ruleFor(listKey, ruleOf(source, narrowing, orderOf(order), inTrash));
  const heard = useHeard(source.kind === "folder" && !narrowing);
  // The folder shown here, once its way was read, and one of them gone from the person's reach meanwhile: what went
  // out of their reach elsewhere has the list, and the way to the folder, read again (following.ts).
  const showing = useRef<string | null>(null);
  const [lost, setLost] = useState<string | null>(null);
  const gone = lost === key;
  const { items: files, more, all, cut } = usePages(
    (token) => api.list(query, order, token).then((answer) => ({ items: answer.files, next: answer.nextPageToken, cut: answer.incompleteSearch })),
    // A list only the server can say holds an item changed elsewhere reads again as one does.
    listKey, `${tick} ${heard} ${lostHeard}`, fail, {
      keep: keptFiles, edits: fileEdits,
      // Ordered anew, a list read to its end shows in the new order at once, as the server is asked.
      guess: (next, left) => {
        const [was, wanted] = [left?.key.split("\n"), next.split("\n")];
        const compare = orderOf(wanted[1] ?? "");
        return left?.whole && compare && was?.[0] === wanted[0] ? [...left.items].sort(compare) : undefined;
      },
    },
  );
  useEffect(() => void (files && knowFolders(files)), [files]);
  // The shared drives what a search found is in, for its place chip, as the original's lists them.
  const foundDrives = useMemo(() => (search ? [...new Set((files ?? []).flatMap((file) => (file.driveId ? [file.driveId] : [])))] : []), [search, files]);
  // The place listed: a folder, or what the list is of. An item to be picked here is this list's alone.
  const here = source.kind === "folder" ? source.id : source.kind;
  const { selected, setSelected, clear, picked, select, anchor, setAnchor, cursor, setCursor } = usePicking(files, here);
  useEffect(() => clear(), [key, clear]);
  // An item to be picked that isn't on the list's first pages is read on to, a page at a time until it shows;
  // the list left, it is let go, so that no other list reads on for it.
  useEffect(() => {
    const id = stillToPick(here);
    if (id && files && more && !files.some((file) => file.id === id)) more();
  }, [key, files, more]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => () => letGoOfPick(here), [here]);

  useEffect(() => {
    if (source.kind !== "folder" || source.id === about.rootFolderId) return void (setTrail([]), setShared(null));
    // The way to a folder the screens know of shows at once; the server's says the rest.
    const known = knownTrail(source.id, about.rootFolderId);
    if (known.length) {
      setTrail(known);
      const top = known[0];
      setShared(top.driveId && top.id === top.driveId ? (knownDrives.get(top.driveId) ?? null) : null);
    }
    let live = true;
    (async () => {
      const path: DriveFile[] = [];
      let id: string | undefined = source.id;
      // Up to the top, which a folder as deep as folders go reaches.
      while (id && id !== about.rootFolderId && path.length <= FOLDER_DEPTH) {
        // Above the folder shared with the person there is nothing of theirs to show.
        const folder: DriveFile | null = await api.get(id).catch((error: unknown) => {
          if (path.length) return null;
          throw error;
        });
        if (folder && isNamedOnly(folder) && !path.length) {
          // One they see by its name alone, in a folder above it, opens no more than one they don't see at all.
          if (live) setClosedFolder({ id: source.id });
          return;
        }
        if (!folder || isNamedOnly(folder)) break;
        path.unshift(folder);
        id = folder.parents?.[0];
      }
      // A shared drive's folders lead up to the drive, whose page heads with it.
      const top = path[0];
      const inDrive = top?.driveId && top.id === top.driveId ? await api.drive(top.driveId) : null;
      if (inDrive) knownDrives.set(inDrive.id, inDrive);
      knowFolders(path);
      if (live) (setTrail(path), setShared(inDrive), (showing.current = key));
    })().catch((error: unknown) => {
      if (!live) return;
      setTrail([]);
      setShared(null);
      // One shown here that went out of their reach shows nothing more of it, as the original's empties;
      // a folder they have no access to is asked for on a page of its own, as the original's.
      if (showing.current === key && outOfReach(error)) setLost(key);
      else if (error instanceof ApiError && error.status === 404) setClosedFolder({ id: source.id, gone: error.gone });
    });
    return () => {
      live = false;
    };
  }, [key, about.rootFolderId, tick, lostHeard]);
  // What is done to a folder on the way shows in the path as in the lists.
  useEffect(() => fileEdits.listen((edit) => setTrail((now) => (now.length ? now.map((folder) => edited(folder, edit)) : now))), []);
  useEffect(() => shownDrives.edits.listen((edit) => setShared((now) => now && editedThing(now, edit))), []);
  useEffect(() => {
    setCurrentDrive(shared);
    return () => setCurrentDrive(null);
  }, [shared, setCurrentDrive]);
  // What the details pane tells of while nothing here is picked.
  const listedId = source.kind === "folder" ? source.id : null;
  const listedRoot = listedId === about.rootFolderId;
  const last = trail[trail.length - 1];
  const listedName = gone ? undefined : listedRoot ? t("nav.myDrive") : last?.id === listedId ? last?.name : undefined;
  const listedDrive = shared !== null && trail.length === 1;
  // A folder they only see takes nothing in: no new item, no file dropped.
  const shut = !listedRoot && last?.id === listedId && last?.capabilities?.canAddChildren === false;
  const received = !listedRoot && shared === null && receivedTrail(trail, about.rootFolderId);
  useTabTitle(listedId ? (gone ? t("place.folder") : listedName) : undefined);
  useEffect(() => {
    setPlace(listedId && listedName !== undefined ? { id: listedId, name: listedName, root: listedRoot, drive: listedDrive, shut, received, folder: listedRoot || listedDrive ? undefined : last } : null);
    return () => setPlace(null);
  }, [listedId, listedName, listedRoot, listedDrive, shut, received, last, setPlace]);


  // What narrows the list is said as it changes.
  const narrowed = [chips.type, chips.people?.length || chips.notMine, chips.after || chips.before].filter(Boolean).length;
  const told = useRef(narrowed);
  useEffect(() => {
    if (told.current === narrowed) return;
    told.current = narrowed;
    announce(narrowed ? t("announce.filters", { count: narrowed }) : t("announce.noFilters"));
  }, [narrowed]);

  const menuOf = (files: DriveFile[], trashed?: () => void) =>
    fileMenu(files, actions, {
      trashed,
      elsewhere: source.kind !== "folder",
      asksToSign: about.leafenCanRequestSignatures,
      into,
      showDetails: (_file, tab, part) => (setDetailsTab(tab ?? "details"), setDetailsPart(part ?? null), setDetailsOpen(true)),
      colors: about.folderColorPalette,
    });
  const openMenu = (file: DriveFile, x: number, y: number) => {
    const targets = selected.has(file.id) ? picked : [file];
    setMenu({ items: menuOf(targets.length ? targets : [file]), x, y });
  };
  // A folder's own title, as the original's: a new folder in it, then the folder's own menu — what it is, not what is made;
  // put in the trash from there, the list goes up to the folder it was in.
  const openFolderMenu = (folder: DriveFile, x: number, y: number) =>
    setMenu({
      items: [
        { label: t("new.folder"), icon: "newFolder", shortcut: shownKey("^C F"), onSelect: () => actions.newFolder(folder.id) }, "separator",
        ...menuOf([folder], () => go(folderPath(folder.parents?.[0] ?? about.rootFolderId, about.rootFolderId))),
      ],
      x,
      y,
    });

  // Where pasted items go: the folder listed, once its path is read.
  const listedFolder: DriveFile | null =
    source.kind !== "folder" ? null
    : source.id === about.rootFolderId ? { id: source.id, name: t("nav.myDrive"), mimeType: FOLDER }
    : trail[trail.length - 1]?.id === source.id ? trail[trail.length - 1] : null;
  useListKeys({
    files, all, picked, setSelected, anchor, setAnchor, cursor, setCursor, layout, area, actions,
    folder: listedFolder,
    goUp: trail.length ? () => go(folderPath(trail[trail.length - 2]?.id ?? about.rootFolderId, about.rootFolderId)) : null,
    // ^⇧A takes the keyboard to the folder's title, as the original's, whose menu Enter then opens.
    openMenu, openFolderMenu: source.kind === "folder" ? () => document.querySelector<HTMLElement>(".view-title .crumb.current, .view-title .drive-name")?.focus() : null,
    showCard: setCard, sounds: settings.sounds, notify,
  });

  const dropOnto = (folder: DriveFile, ids: string[]) => {
    const moving = (files ?? []).filter((file) => ids.includes(file.id));
    if (moving.length) void actions.moveTo(moving, folder).catch(fail);
  };
  const dropOn = (folder: DriveFile) => ({
    onDragOver: (event: DragEvent) => {
      if (event.dataTransfer.types.includes(DRAG_TYPE)) event.preventDefault();
    },
    onDrop: (event: DragEvent) => {
      const raw = event.dataTransfer.getData(DRAG_TYPE);
      if (!raw) return;
      event.preventDefault();
      event.stopPropagation();
      dropOnto(folder, JSON.parse(raw) as string[]);
    },
  });
  const dropTarget = source.kind === "folder" && !shut ? source.id : null;
  const atDrive = shared !== null && trail.length === 1;
  // Where the computer's files dropped here go, as the pill under the list names it.
  const dropPlace = filesOver ? { name: filesOver.name, icon: "folder" as const }
    : !last || dropTarget === about.rootFolderId ? { name: t("nav.myDrive"), icon: "drive" as const }
    : atDrive && shared ? { name: shared.name, icon: "sharedDrive" as const } : { name: last.name, icon: "folder" as const };
  const head =
    source.kind === "folder" && trail.length && !atDrive ? (
      <FolderPath trail={trail} inDrive={shared !== null} dropOn={dropOn} onMenu={openFolderMenu} onShare={(folder) => actions.share([folder])} />
    ) : (
      title
    );

  const { columns, main } = columnsFor(source, sort, chips, shared !== null);
  const names = useNames(files, about.rootFolderId, columns.includes("location"));
  // The heads that order the list: the name's, and that of the time it shows.
  const heads: Partial<Record<Column | "name", SortKey>> = {};
  for (const one of sortKeys(source)) {
    const column = one === "name" ? one : timeColumns[one];
    if (column && (column === "name" || columns.includes(column))) heads[column] = one;
  }
  const sorted = {
    column: sort.key === "name" ? ("name" as const) : (timeColumns[sort.key] ?? null), descending: sort.descending,
    by: Object.keys(heads) as (Column | "name")[], onSort: (column: Column | "name") => heads[column] && reorder(sortedBy(sort, heads[column])),
  };
  // A list by time is cut into dates, unless its folders come before its files.
  const group =
    source.kind === "recent" ? (file: DriveFile) => dateGroup(recency(file))
    : search || sort.foldersFirst ? undefined
    : sort.key === "sharedWithMeTime" ? (file: DriveFile) => dateGroup(file.sharedWithMeTime)
    : sort.key === "modifiedTime" ? (file: DriveFile) => dateGroup(file.modifiedTime)
    : sort.key === "modifiedByMeTime" ? (file: DriveFile) => dateGroup(file.modifiedByMeTime, t("group.neverChanged"))
    : sort.key === "viewedByMeTime" ? (file: DriveFile) => dateGroup(file.viewedByMeTime, t("group.neverOpened"))
    : undefined;

  return (
    <div
      className={`file-view${dropping && !filesOver ? " dropping" : ""}`}
      ref={area}
      tabIndex={-1}
      onClick={(event) => {
        // A click that ends drawing the box keeps what the box picked.
        if (banded.current) return void (banded.current = false);
        if (event.target === area.current) clear();
      }}
      onMouseDown={(event) => {
        // Dragging from an empty part of the list draws a box that picks the items it crosses.
        const start = event.target as HTMLElement;
        if (event.button !== 0 || start.closest("[data-id], button, input, .chip-bar, .selection-bar, .setup, .view-head")) return;
        const box = area.current?.getBoundingClientRect();
        if (!box) return;
        const from = { x: event.clientX, y: event.clientY };
        const kept = event.metaKey || event.ctrlKey ? new Set(selected) : new Set<string>();
        const moveTo = (move: globalThis.MouseEvent) => {
          const rect = { x: Math.min(from.x, move.clientX), y: Math.min(from.y, move.clientY), w: Math.abs(move.clientX - from.x), h: Math.abs(move.clientY - from.y) };
          if (rect.w < 4 && rect.h < 4) return;
          banded.current = true;
          setBand({ x: rect.x - box.left, y: rect.y - box.top + (area.current?.scrollTop ?? 0), w: rect.w, h: rect.h });
          const next = new Set(kept);
          area.current?.querySelectorAll<HTMLElement>("[data-id]").forEach((row) => {
            const r = row.getBoundingClientRect();
            if (r.right > rect.x && r.left < rect.x + rect.w && r.bottom > rect.y && r.top < rect.y + rect.h) next.add(row.dataset.id ?? "");
          });
          setSelected(next);
        };
        const stop = () => {
          setBand(null);
          window.removeEventListener("mousemove", moveTo);
          window.removeEventListener("mouseup", stop);
        };
        window.addEventListener("mousemove", moveTo);
        window.addEventListener("mouseup", stop);
      }}
      onDragOver={(event) => {
        if (!event.dataTransfer.types.includes("Files")) return;
        event.preventDefault();
        // Where nothing can be put, the browser would open the file in the drive's place.
        if (!dropTarget) return void (event.dataTransfer.dropEffect = "none");
        setDropping(true);
      }}
      onDragLeave={(event) => event.currentTarget === event.target && (setDropping(false), setFilesOver(null))}
      onDrop={(event) => {
        setDropping(false);
        setFilesOver(null);
        if (!dropTarget) return;
        event.preventDefault();
        droppedFiles(event.dataTransfer).then((sent) => uploadFiles(sent, dropTarget), fail);
      }}
    >
      {dropTarget && (dropping || filesOver) && <DropHint area={area} name={dropPlace.name} icon={dropPlace.icon} />}
      <div className={`view-head${atDrive ? " at-drive" : ""}`}>
        <h1 className="view-title">{atDrive ? <DriveHead drive={shared} /> : head}</h1>
        <div className="view-tools">
          {/* Its managers have the members at hand over the list; the original shows others none there. */}
          {atDrive && shared.capabilities.canManageMembers && <MembersButton drive={shared} />}
          <LayoutToggle />
          <DetailsButton />
        </div>
      </div>
      {picked.length > 0 ? (
        <SelectionBar files={picked} inFolder={source.kind === "folder"} onClear={clear} onMore={(x, y) => openMenu(picked[0], x, y)} />
      ) : (
        // An empty folder keeps its chips, as the original's.
        <ChipBar search={chips} onChange={narrow} found={search} drives={foundDrives} />
      )}
      {/* Where the folder is known to be the person's, not a shared drive's nor one gone from their reach, as the original's. */}
      {setup && !shared && !gone && (listedRoot || trail.length > 0) && <SetupCards />}
      {layout === "grid" && files !== null && files.length > 0 && <SortRow source={source} sort={sort} onSort={reorder} />}
      {files === null ? (
        <>
          {/* A list not read yet still shows its heads, the order picked among them, while it is. */}
          {layout === "list" && <FileTable files={[]} columns={columns} main={main} sorted={sorted} headEnd={<SortButton source={source} sort={sort} onSort={reorder} />}
            layout={layout} selected={selected} onSelect={select} onOpen={actions.open} onMenu={openMenu} onAction={actions.inRow} />}
          <div className="muted pad">{t("app.loading")}</div>
        </>
      ) : files.length === 0 ? (
        <div className={`empty${source.kind === "folder" ? " in-folder" : ""}`}>
          <div className="empty-art" aria-hidden />
          {atDrive ? (
            <>
              <h2>{t("drives.emptyDriveTitle")}</h2>
              <p>{t("drives.emptyDriveBody")}</p>
            </>
          ) : (
            <>
              <h2>{t(emptyTitle)}</h2>
              <p>{t(emptyBody)}</p>
              {cut && <p>{t("list.cut")}</p>}
              {(narrowing || (search && chips.rest.length > 0)) && (
                <button className="pill-button primary empty-narrow" onClick={() => narrow(wordsOf(chips))}>
                  {t("chip.clearActive")}
                </button>
              )}
            </>
          )}
        </div>
      ) : (
        <>
        <FileTable
          files={files}
          columns={columns}
          main={main}
          sorted={sorted}
          headEnd={<SortButton source={source} sort={sort} onSort={reorder} />}
          layout={layout}
          selected={selected}
          onSelect={select}
          onOpen={actions.open}
          onMenu={openMenu}
          onAction={actions.inRow}
          location={(file) => (file.parents?.[0] === about.rootFolderId ? t("nav.myDrive") : names.get(file.parents?.[0] ?? "") ?? (file.ownedByMe || file.driveId ? "" : t("nav.sharedWithMe")))}
          // What a search finds in a shared drive is marked so and has no owner shown, as the original's.
          owner={(file) => (file.driveId ? (search ? "" : names.get(file.driveId)) : undefined)}
          markDrives={search}
          // A shared drive's folders name who changed each item last, after its date, as the original's.
          whoModified={shared !== null && source.kind === "folder"}
          onDropOnto={dropOnto}
          // As the original, a folder's rows take the computer's files only on a folder's own screen.
          onFilesOnto={dropTarget ? (folder, data) => void droppedFiles(data).then((sent) => (setDropping(false), uploadFiles(sent, folder.id)), fail) : undefined}
          onFilesOver={setFilesOver}
          hoverCards={settings.hoverCards}
          group={group}
          cursor={cursor}
          card={card}
          onCardClosed={() => setCard(null)}
        />
        <ListEnd more={more} cut={cut} />
        </>
      )}
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" />}
      {band && <div className="select-band" style={{ left: band.x, top: band.y, width: band.w, height: band.h }} aria-hidden />}
    </div>
  );
}

export function SelectionBar({ files, inFolder = false, onClear, onMore }: {
  files: DriveFile[];
  /** Whether the list is the folder the items are in. */
  inFolder?: boolean;
  onClear: () => void; onMore: (x: number, y: number) => void;
}) {
  const actions = useActions();
  const movable = files.every((file) => file.capabilities?.canMoveItemWithinDrive !== false);
  // A shortcut's menu has what its item and it can do apart: here is only what a press means one thing for.
  const shortcut = files.length === 1 && files[0].mimeType === SHORTCUT;
  // Nor of a folder seen by its name alone, whose menu has all there is.
  const named = files.some(isNamedOnly);
  const putAway = canPutAway(files, inFolder);
  return (
    <div className="selection-bar" role="toolbar" aria-label={t("selection.label")}>
      <button className="icon-button small" aria-label={t("selection.clear")} onClick={onClear}>
        <Icon name="close" size={18} />
      </button>
      <span className="selection-count">{t("selection.count", { count: files.length })}</span>
      {!shortcut && !named && (
        <>
          <button className="icon-button small" aria-label={t("row.share")} data-tip={tipWith(t("row.share"), "⌥⌘A")} onClick={() => actions.share(files)}>
            <Icon name="share" size={18} />
          </button>
          {/* Not offered at all where it may not be done, as the original leaves it out of the bar. */}
          {allCan(files, "canDownload") && (
            <button className="icon-button small" aria-label={t("row.download")} onClick={() => void actions.download(files)}>
              <Icon name="download" size={18} />
            </button>
          )}
          <button className="icon-button small" aria-label={t("selection.move")} data-tip={tipWith(t("selection.move"), "⌥⌘M")} disabled={!movable} onClick={() => actions.move(files)}>
            <Icon name="move" size={18} />
          </button>
        </>
      )}
      {!named && (
        <button className="icon-button small" aria-label={t(putAway && files.some(onlyTakenOut) ? "menu.takeOut" : "selection.trash")} disabled={!putAway} onClick={() => actions.trash(files)}>
          <Icon name="trash" size={18} />
        </button>
      )}
      {!shortcut && !named && (
        <button className="icon-button small" aria-label={t("selection.copyLink")} onClick={() => void actions.copyLink(files)}>
          <Icon name="link" size={18} />
        </button>
      )}
      <button className="icon-button small" aria-label={t("row.more")} aria-haspopup="menu" onClick={(event) => (({ x, y }) => onMore(x, y))(pointOf(event))}>
        <Icon name="more" size={18} />
      </button>
    </div>
  );
}
