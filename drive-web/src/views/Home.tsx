// Home: the welcome, suggested folders and suggested files with the reason
// each is suggested and where it is, picked and opened as in any list.
import { useLayoutEffect, useMemo, useRef, useState } from "react";
import { usePages } from "@leafen/shared-web/listPages";
import { api, FOLDER, quoted, SHORTCUT, type DriveFile } from "../api";
import { useActions } from "../files/actions";
import { useHeard } from "../files/following";
import { fileEdits, keptFiles, ruleFor } from "../files/shown";
import { droppedFiles } from "../files/dropped";
import { DropHint } from "../files/fileDrop";
import { fileMenu } from "../files/fileMenu";
import { FileTable } from "../files/FileTable";
import { SelectionBar } from "../files/SelectionBar";
import { useListKeys } from "../files/listKeys";
import { useNames } from "../files/names";
import { usePicking } from "../files/picking";
import { SetupCards } from "../files/SetupCards";
import { formatWhen } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { LayoutToggle } from "../files/LayoutToggle";
import { DetailsButton } from "../shell/DetailsButton";
import { pointOf } from "../shell/pointOf";
import { offItems, ViewList } from "../shell/View";
import { useDrive } from "../state";
import { useIntoWorkspaces } from "./workspaceDeeds";

// The suggestions are the person's items by how lately they were at them, folders and files apart. What changes
// elsewhere — an item added, renamed, its sharing or its download changed, in another tab, by another person or an
// agent — shows here as in every list of the drive (files/following.ts): changed in place, out once it is in the
// trash, and read again when something may have come in.
const ORDER = "recency desc";
// A file is suggested for what the person has had to do with it — it is theirs, was shared with them, or they opened or
// changed it —, which is the reason said beside it. One that is theirs to see only as it is in a folder shared with them, or
// in a shared drive, isn't until then.
const EVER = "1970-01-01T00:00:00Z";
const KNOWN = `('me' in owners or sharedWithMe = true or viewedByMeTime > '${EVER}' or modifiedByMeTime > '${EVER}')`;
const isKnown = (file: DriveFile) => Boolean(file.ownedByMe || file.sharedWithMeTime || file.viewedByMeTime || file.modifiedByMeTime);
// An item is suggested itself, never by a shortcut to it, which may lead to what is gone or closed to them now.
const suggestions = (folders: boolean) => {
  const query = `mimeType ${folders ? `= ${quoted(FOLDER)}` : `!= ${quoted(FOLDER)} and mimeType != ${quoted(SHORTCUT)}`} and trashed = false and removedByMe = false and leafenUnsuggested = false${folders ? "" : ` and ${KNOWN}`}`;
  const key = `\n${query}\n${ORDER}`;
  ruleFor(key, { belongs: (file) => (file.trashed || file.removedByMe || (file.mimeType === FOLDER) !== folders || (!folders && (file.mimeType === SHORTCUT || !isKnown(file))) ? false : undefined) });
  return { key, read: (token?: string) => api.list(query, ORDER, token).then((answer) => ({ items: answer.files, next: answer.nextPageToken })) };
};
const FOLDERS = suggestions(true);
const FILES = suggestions(false);
const NONE: DriveFile[] = [];

export function Home() {
  const { about, layout, tick, fail, settings, notify, setDetailsOpen, setDetailsTab, setDetailsPart, uploadFiles } = useDrive();
  // The computer's files dropped on Home go into My Drive.
  const [dropping, setDropping] = useState(false);
  const actions = useActions();
  const heard = useHeard(false);
  const folders = usePages(FOLDERS.read, FOLDERS.key, `${tick} ${heard}`, fail, { keep: keptFiles, edits: fileEdits }).items ?? NONE;
  const files = usePages(FILES.read, FILES.key, `${tick} ${heard}`, fail, { keep: keptFiles, edits: fileEdits }).items;
  const [showFolders, setShowFolders] = useState(true);
  const [showFiles, setShowFiles] = useState(true);
  const into = useIntoWorkspaces();
  const [card, setCard] = useState<string | null>(null);
  const area = useRef<HTMLDivElement>(null);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const [all, setAll] = useState(false);
  // What the person said is not a helpful suggestion goes at once, and stays out wherever they open Home.
  const [unhelpful, setUnhelpful] = useState<string[]>([]);
  const notHelpful = (gone: DriveFile[]) => {
    const said = gone.map((file) => file.id);
    setUnhelpful((now) => [...now, ...said]);
    clear();
    Promise.all(said.map((id) => api.update(id, { leafenUnsuggested: true }))).catch((error: unknown) => {
      fail(error);
      setUnhelpful((now) => now.filter((id) => !said.includes(id)));
    });
  };
  // Why, said beside it: what came last of its being changed or opened by them or shared with them — and a file of
  // theirs not touched since it was put in the drive, the view its making counts as theirs, uploaded then.
  const reason = (file: DriveFile) => {
    const [last] = ([
      ["home.reason.modified", file.modifiedByMeTime],
      ["home.reason.opened", file.viewedByMeTime],
      ["home.reason.shared", file.ownedByMe ? undefined : file.sharedWithMeTime],
    ] as const).flatMap(([why, time]) => (time && time !== file.createdTime ? [{ why, time }] : [])).sort((a, b) => Date.parse(b.time) - Date.parse(a.time));
    if (last) return t(last.why, { time: formatWhen(last.time) });
    // Theirs, or one they made in a folder of another's or in a shared drive.
    return t(file.viewedByMeTime ? "home.reason.uploaded" : "home.reason.created", { time: formatWhen(file.createdTime) });
  };
  const kept = useMemo(() => files?.filter((file) => !unhelpful.includes(file.id)) ?? null, [files, unhelpful]);
  const shown = useMemo(() => (kept ? (all ? kept : kept.slice(0, 20)) : []), [kept, all]);
  // The folders are one line of cards, as many as stand across; a phone's one across, the first four.
  const cards = useRef<HTMLDivElement>(null);
  const [across, setAcross] = useState(4);
  const helpful = useMemo(() => folders.filter((folder) => !unhelpful.includes(folder.id)), [folders, unhelpful]);
  const suggested = useMemo(() => helpful.slice(0, across), [helpful, across]);
  const carded = showFolders && helpful.length > 0;
  useLayoutEffect(() => {
    const grid = cards.current;
    if (!grid) return;
    const count = () => setAcross(((columns) => (columns > 1 ? columns : 4))(getComputedStyle(grid).gridTemplateColumns.split(" ").length));
    const watch = new ResizeObserver(count);
    count();
    watch.observe(grid);
    return () => watch.disconnect();
  }, [carded]);
  const listed = useMemo(() => [...(showFolders ? suggested : []), ...(showFiles ? shown : [])], [suggested, shown, showFolders, showFiles]);
  const names = useNames(listed, about.rootFolderId);
  const { selected, setSelected, clear, letGo, picked, select, anchor, setAnchor, cursor, setCursor } = usePicking(listed);
  const where = (file: DriveFile) => {
    const parent = file.parents?.[0];
    if (parent === about.rootFolderId) return t("nav.myDrive");
    return (parent && names.get(parent)) ?? (file.ownedByMe ? "" : t("nav.sharedWithMe"));
  };
  const openMenu = (file: DriveFile, x: number, y: number) =>
    setMenu({
      items: fileMenu(selected.has(file.id) ? picked : [file], actions, {
        into,
        elsewhere: true, viewsOnly: true, asksToSign: about.leafenCanRequestSignatures,
        showDetails: (_file, tab, part) => (setDetailsTab(tab ?? "details"), setDetailsPart(part ?? null), setDetailsOpen(true)),
        colors: about.folderColorPalette,
        beside: [["not-helpful", { label: t("dialog.notHelpful"), icon: "notHelpful", onSelect: () => notHelpful(selected.has(file.id) ? picked : [file]) }]],
      }),
      x,
      y,
    });
  useListKeys({
    files: listed, all: async () => listed, picked, setSelected, anchor, setAnchor, cursor, setCursor, layout, area, actions,
    folder: null, goUp: null, openMenu, openFolderMenu: null, showCard: setCard, sounds: settings.sounds, notify,
  });
  return (
    <div
      className={`file-view home${dropping ? " dropping" : ""}`}
      ref={area}
      tabIndex={-1}
      onClick={(event) => offItems(event) && letGo()}
      onDragOver={(event) => {
        if (!event.dataTransfer.types.includes("Files")) return;
        event.preventDefault();
        setDropping(true);
      }}
      onDragLeave={(event) => event.currentTarget === event.target && setDropping(false)}
      onDrop={(event) => {
        setDropping(false);
        if (!event.dataTransfer.types.includes("Files")) return;
        event.preventDefault();
        droppedFiles(event.dataTransfer).then((sent) => uploadFiles(sent, about.rootFolderId), fail);
      }}
    >
      {dropping && <DropHint area={area} name={t("nav.myDrive")} icon="drive" />}
      <ViewList>
        <SetupCards />
        <div className="view-head">
          <h1 className="view-title">{t("home.welcome")}</h1>
          <div className="view-tools">
            <DetailsButton />
          </div>
        </div>
        {picked.length > 0 && (
          <div className="picked-place">
            <SelectionBar files={picked} onClear={clear} onMore={(x, y) => openMenu(picked[0], x, y)} />
          </div>
        )}
        {suggested.length > 0 && (
          <section>
            <button className="section-toggle" onClick={() => setShowFolders(!showFolders)} aria-expanded={showFolders}>
              <Icon name={showFolders ? "down" : "right"} size={18} /> {t("home.suggestedFolders")}
            </button>
            {showFolders && (
              <div className="folder-cards" ref={cards} role="grid" aria-label={t("home.suggestedFolders")}>
                {suggested.map((folder) => (
                  <div
                    key={folder.id}
                    role="gridcell"
                    tabIndex={-1}
                    aria-selected={selected.has(folder.id)}
                    data-id={folder.id}
                    className={`folder-card${selected.has(folder.id) ? " selected" : ""}${cursor === folder.id && !selected.has(folder.id) ? " cursor" : ""}`}
                    onClick={(event) => select(folder, event)}
                    onDoubleClick={() => actions.open(folder)}
                    onContextMenu={(event) => {
                      event.preventDefault();
                      if (!selected.has(folder.id)) select(folder, event);
                      openMenu(folder, event.clientX, event.clientY);
                    }}
                  >
                    <KindIcon kind="folder" color={folder.folderColorRgb} size={24} shared={folder.shared} />
                    <span className="folder-card-said">
                      <span className="file-name" title={folder.name}>{folder.name}</span>
                      {/* One others have too says so; the person's own alone says nothing. */}
                      {(folder.shared || folder.driveId) && <span className="folder-card-place">{t("home.location", { place: t("nav.sharedWithMe") })}</span>}
                    </span>
                    <button className="icon-button small" aria-label={t("row.more")} onClick={(event) => {
                      event.stopPropagation();
                      const { x, y } = pointOf(event);
                      openMenu(folder, x, y);
                    }}>
                      <Icon name="more" size={18} />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </section>
        )}
        <section>
          <div className="section-row">
            <button className="section-toggle" onClick={() => setShowFiles(!showFiles)} aria-expanded={showFiles}>
              <Icon name={showFiles ? "down" : "right"} size={18} /> {t("home.suggestedFiles")}
            </button>
            <LayoutToggle large />
          </div>
          {showFiles && files === null && <div className="muted pad">{t("app.loading")}</div>}
          {showFiles && kept && kept.length === 0 && (
            <div className="empty">
              <div className="empty-art" aria-hidden />
              <h2>{t("empty.myDrive.title")}</h2>
              <p>{t("empty.myDrive.body")}</p>
            </div>
          )}
          {showFiles && kept && kept.length > 0 && (
            <>
              <FileTable
                files={shown}
                columns={["reason", "owner", "location"]}
                keep={["reason", "location", "owner"]}
                layout={layout}
                selected={selected}
                onSelect={select}
                onOpen={actions.open}
                onMenu={openMenu}
                onAction={actions.inRow}
                reason={reason}
                location={where}
                markDrives
                hoverCards={settings.hoverCards}
                cursor={cursor}
                card={card}
                onCardClosed={() => setCard(null)}
              />
              {!all && kept.length > shown.length && (
                <button className="text-button primary more-link" onClick={() => setAll(true)}>
                  {t("home.more")}
                </button>
              )}
            </>
          )}
        </section>
      </ViewList>
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" />}
    </div>
  );
}
