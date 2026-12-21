// The trash, as the original's: whose trash it is (My Drive's or a shared
// drive's, picked from the title), its chips, the line about thirty days with
// Empty trash, and what was put in it — restored or deleted for good from
// its menu or the bar over the list.
import { useEffect, useMemo, useRef, useState } from "react";
import { api, type DriveFile, type SharedDrive } from "../api";
import { useActions } from "../files/actions";
import { trashMenu } from "../files/fileMenu";
import { FileTable } from "../files/FileTable";
import { useListKeys } from "../files/listKeys";
import { usePicking } from "../files/picking";
import { LayoutToggle } from "../files/LayoutToggle";
import { dateGroup } from "../files/dateGroups";
import { ChipBar } from "../files/SearchChips";
import type { Search } from "../files/searchQuery";
import { ListEnd, usePages } from "../files/pages";
import { keepSort, orderFor, queryFor, sortOf, timeColumns, type Sort } from "../files/listing";
import { SortButton, sortedBy, SortRow } from "../files/Sorting";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { go } from "../router";
import { DetailsButton } from "../shell/DetailsButton";
import { useDrive } from "../state";
import { fileEdits, keptFiles, orderOf, ruleFor } from "../files/shown";
import { useHeard } from "../files/following";

export function Trash({ driveId }: { driveId?: string }) {
  const { about, tick, fail, layout, setFocused, setDetailsOpen, setDetailsTab, setDetailsPart, settings, notify } = useDrive();
  const actions = useActions();
  const [drive, setDrive] = useState<SharedDrive>();
  const [chips, setChips] = useState<Search>({ words: "" });
  const [places, setPlaces] = useState<Record<string, string>>({});
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number; more?: () => void } | null>(null);
  const menuUp = useRef<typeof menu>(null);
  menuUp.current = menu;
  const source = useMemo(() => ({ kind: "trash" as const, driveId }), [driveId]);
  // Its order, as the original's: by when each went in, newest first, until another is picked.
  const [sort, setSort] = useState<Sort>(() => sortOf(source, false));
  const reorder = (next: Sort) => (setSort(next), keepSort(source, next));
  const order = orderFor(source, sort);
  useEffect(() => {
    let live = true;
    setDrive((now) => (now?.id === driveId ? now : undefined));
    if (driveId) api.drive(driveId).then((read) => live && setDrive(read), () => undefined);
    return () => {
      live = false;
    };
  }, [driveId, tick]);
  // What went in on its own shows — the drive picks those (explicitlyTrashed);
  // what went in inside a folder comes back with it.
  const query = `${queryFor(source, chips)} and explicitlyTrashed = true`;
  const listKey = `${driveId ?? ""}\n${query}\n${order}`;
  // What is taken out of the trash leaves it at once; what goes in shows as the trash is read.
  ruleFor(listKey, { belongs: (file) => (file.trashed ? undefined : false), compare: orderOf(order) });
  const heard = useHeard(false);
  const { items: files, more, all } = usePages(
    (token) => api.list(query, order, token, driveId).then((answer) => ({ items: answer.files, next: answer.nextPageToken })),
    listKey, `${tick} ${heard}`, fail, { keep: keptFiles, edits: fileEdits },
  );
  // It picks as every list picks (⇧ up to an item, across its days too), and takes the list's keys, as the original's.
  const { selected, setSelected, picked, select, anchor, setAnchor, cursor, setCursor } = usePicking(files);
  const [card, setCard] = useState<string | null>(null);
  const area = useRef<HTMLDivElement>(null);
  useEffect(() => setSelected(new Set()), [driveId, tick, setSelected]);
  // Each folder an item was in is asked for once, its answer or its refusal
  // kept, however the answers come back.
  const asked = useRef(new Set<string>());
  useEffect(() => {
    for (const id of new Set((files ?? []).map((file) => file.parents?.[0]))) {
      if (!id || asked.current.has(id)) continue;
      asked.current.add(id);
      if (id === about.rootFolderId) setPlaces((now) => ({ ...now, [id]: t("nav.myDrive") }));
      else api.oneOf(id).then((folder) => setPlaces((now) => ({ ...now, [id]: folder.name })), () => undefined);
    }
  }, [files, about.rootFolderId]);
  const showDetails = (file: DriveFile, tab: "details" | "activity" = "details", part?: "limits") =>
    (setFocused(file), setDetailsTab(tab), setDetailsPart(part ?? null), setDetailsOpen(true));
  const openMenu = (file: DriveFile, x: number, y: number) =>
    setMenu({ items: trashMenu(selected.has(file.id) ? picked : [file], actions, showDetails), x, y });
  useListKeys({
    files, all, picked, setSelected, anchor, setAnchor, cursor, setCursor, layout, area, actions,
    folder: null, goUp: null, openMenu, openFolderMenu: null, showCard: setCard, sounds: settings.sounds, notify, kept: true,
  });
  const placeMenu = (drives: SharedDrive[]): MenuItem[] => [
    { label: t("nav.myDrive"), icon: "drive", checked: !driveId, onSelect: () => go("/drive/trash") },
    ...(drives.length ? (["separator"] as MenuItem[]) : []),
    ...drives.map((item) => ({ label: item.name, icon: "sharedDrive" as const, checked: item.id === driveId, onSelect: () => go(`/drive/trash/${item.id}`) })),
  ];
  // The shared drives come into the menu while it is up, a page at a time: the first as it opens, each next as its end
  // comes into sight — so opening it reads as much in an organization of a thousand drives as of a few.
  const openPlaces = ({ left: x, bottom: y }: DOMRect) => {
    let drives: SharedDrive[] = [];
    // The next page's token: "" before the first, none after the last.
    let next: string | undefined = "";
    let reading = false;
    const more = () => {
      if (reading || next === undefined || !still()) return;
      reading = true;
      api.drives("", next || undefined).then((page) => {
        reading = false;
        if (!still()) return;
        drives = [...drives, ...page.drives];
        next = page.nextPageToken || undefined;
        setMenu((up = menuUp.current = { items: placeMenu(drives), x, y, more }));
      }, () => void (reading = false));
    };
    let up: NonNullable<typeof menu> | null = { items: placeMenu([]), x, y, more };
    const still = () => menuUp.current === up;
    setMenu(up);
    menuUp.current = up;
  };
  const [before, after] = t("trash.title", { place: "\u0000" }).split("\u0000");
  // Only those who may delete a shared drive's items for good empty its trash; the original shows the others no notice at all.
  const deletes = !driveId || Boolean(drive?.capabilities.canDeleteChildren);
  const canEmpty = (files?.length ?? 0) > 0 && deletes;
  const can = (key: "canUntrash" | "canDelete") => picked.every((file) => file.capabilities?.[key] !== false);
  return (
    <div className="file-view trash" ref={area} tabIndex={-1} onClick={(event) => event.target === event.currentTarget && setSelected(new Set())}>
      <div className="view-head">
        <h1 className="view-title">
          {before && <span>{before}</span>}
          {/* Its menu opens under it, from its start, as the original's. */}
          <button className="crumb current" onClick={(event) => openPlaces(event.currentTarget.getBoundingClientRect())}>
            {drive?.name ?? t("nav.myDrive")} <Icon name="drop" size={24} />
          </button>
          {after && <span>{after}</span>}
        </h1>
        {/* As the original's trash: its layout and its details beside. */}
        <div className="view-tools">
          <LayoutToggle />
          <DetailsButton />
        </div>
      </div>
      {picked.length > 0 ? (
        <div className="selection-bar" role="toolbar">
          <button className="icon-button small" aria-label={t("selection.clear")} onClick={() => setSelected(new Set())}>
            <Icon name="close" size={18} />
          </button>
          <span className="selection-count">{t("selection.count", { count: picked.length })}</span>
          <button className="icon-button small" aria-label={t("keep.restoreFromTrash")} title={t("keep.restoreFromTrash")} disabled={!can("canUntrash")} onClick={() => void actions.restore(picked)}>
            <Icon name="restore" size={18} />
          </button>
          <button className="icon-button small" aria-label={t("keep.deleteForever")} title={t("keep.deleteForever")} disabled={!can("canDelete")} onClick={() => actions.deleteForever(picked)}>
            <Icon name="trash" size={18} />
          </button>
        </div>
      ) : (
        <ChipBar search={chips} onChange={setChips} people={false} />
      )}
      {/* While items are picked the original's notice steps aside for them; an empty trash has none. */}
      {picked.length === 0 && Boolean(files?.length) && deletes && (
        <div className="banner trash-banner">
          <span className="grow">{t("trash.banner")}</span>
          <button className="text-button" disabled={!canEmpty} onClick={() => actions.emptyTrash(driveId, drive?.name)}>
            {t("keep.emptyButton")}
          </button>
        </div>
      )}
      {files === null ? (
        <div className="muted pad">{t("app.loading")}</div>
      ) : files.length === 0 ? (
        <div className="empty">
          <div className="empty-art" aria-hidden />
          <h2>{t("trash.emptyTitle")}</h2>
          <p>{t("trash.emptyBody")}</p>
        </div>
      ) : (
        <>
        {/* A grid says how it goes, above its groups, as the original's. */}
        {layout === "grid" && <SortRow source={source} sort={sort} onSort={reorder} />}
        <FileTable
          files={files}
          // A shared drive's items are the drive's: its picture and name stand as their owner, and a mark follows their names, as the original's.
          columns={["owner", "trashed", "size", "origin"]}
          owner={driveId ? () => drive?.name ?? "" : undefined}
          ownerFace={driveId ? () => drive : undefined}
          markDrives={Boolean(driveId)}
          main="trashed"
          layout={layout}
          selected={selected}
          cursor={cursor}
          onSelect={select}
          onOpen={actions.open}
          onMenu={openMenu}
          card={card}
          onCardClosed={() => setCard(null)}
          onAction={() => undefined}
          location={(file) => places[file.parents?.[0] ?? ""] ?? ""}
          quiet
          // Cut into dates while it goes by when each went in, as the original's.
          group={sort.key === "trashedTime" ? (file) => dateGroup(file.trashedTime) : undefined}
          sorted={{
            column: sort.key === "name" ? "name" : (timeColumns[sort.key] ?? null), descending: sort.descending, by: ["name", "trashed"],
            onSort: (column) => reorder(sortedBy(sort, column === "name" ? "name" : "trashedTime")),
          }}
          headEnd={<SortButton source={source} sort={sort} onSort={reorder} />}
        />
        <ListEnd more={more} />
        </>
      )}
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" onEnd={menu.more} />}
    </div>
  );
}
