// Home: the welcome, suggested folders and suggested files with the reason
// each is suggested and where it is, picked and opened as in any list.
import { useMemo, useRef, useState } from "react";
import { usePages } from "@leafen/shared-web/listPages";
import { api, FOLDER, quoted, type DriveFile } from "../api";
import { useActions } from "../files/actions";
import { useHeard } from "../files/following";
import { fileEdits, keptFiles, ruleFor } from "../files/shown";
import { droppedFiles } from "../files/dropped";
import { DropHint } from "../files/fileDrop";
import { fileMenu } from "../files/fileMenu";
import { FileTable } from "../files/FileTable";
import { SelectionBar } from "../files/FileView";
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
import { useDrive } from "../state";
import { useIntoWorkspaces } from "./workspaceDeeds";

// The suggestions are the person's items by how lately they were at them, folders and files apart. What changes
// elsewhere — an item added, renamed, its sharing or its download changed, in another tab, by another person or an
// agent — shows here as in every list of the drive (files/following.ts): changed in place, out once it is in the
// trash, and read again when something may have come in.
const ORDER = "recency desc";
// A file is suggested for what the person has had to do with it — it is theirs, was shared with them, or they opened or
// changed it —, which is the reason said beside it. One that is theirs to see only as it is in a folder shared with them, or
// in a shared drive, isn't until then, as the original's.
const EVER = "1970-01-01T00:00:00Z";
const KNOWN = `('me' in owners or sharedWithMe = true or viewedByMeTime > '${EVER}' or modifiedByMeTime > '${EVER}')`;
const isKnown = (file: DriveFile) => Boolean(file.ownedByMe || file.sharedWithMeTime || file.viewedByMeTime || file.modifiedByMeTime);
const suggestions = (folders: boolean) => {
  const query = `mimeType ${folders ? "=" : "!="} ${quoted(FOLDER)} and trashed = false and removedByMe = false and leafenUnsuggested = false${folders ? "" : ` and ${KNOWN}`}`;
  const key = `\n${query}\n${ORDER}`;
  ruleFor(key, { belongs: (file) => (file.trashed || file.removedByMe || (file.mimeType === FOLDER) !== folders || (!folders && !isKnown(file)) ? false : undefined) });
  return { key, read: (token?: string) => api.list(query, ORDER, token).then((answer) => ({ items: answer.files, next: answer.nextPageToken })) };
};
const FOLDERS = suggestions(true);
const FILES = suggestions(false);
const NONE: DriveFile[] = [];

export function Home() {
  const { about, layout, tick, fail, settings, notify, setDetailsOpen, setDetailsTab, setDetailsPart, uploadFiles } = useDrive();
  // The computer's files dropped on Home go into My Drive, as the original's.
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
  // What the person said is not a helpful suggestion goes at once, and stays out wherever they open Home, as the original's.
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
  // As the original says why: shared with them, opened, changed — and a file of theirs not opened since it was put
  // in the drive, the view its making counts as theirs, uploaded then.
  const reason = (file: DriveFile) => {
    if (file.sharedWithMeTime && !file.ownedByMe) return t("home.reason.shared", { time: formatWhen(file.sharedWithMeTime) });
    const made = file.viewedByMeTime === file.createdTime;
    if (file.viewedByMeTime && !made) return t("home.reason.opened", { time: formatWhen(file.viewedByMeTime) });
    if (file.modifiedByMeTime && file.modifiedByMeTime !== file.createdTime) return t("home.reason.modified", { time: formatWhen(file.modifiedByMeTime) });
    // Theirs, or one they made in a folder of another's or in a shared drive.
    return t(made ? "home.reason.uploaded" : "home.reason.created", { time: formatWhen(file.createdTime) });
  };
  const kept = useMemo(() => files?.filter((file) => !unhelpful.includes(file.id)) ?? null, [files, unhelpful]);
  const shown = useMemo(() => (kept ? (all ? kept : kept.slice(0, 20)) : []), [kept, all]);
  const suggested = useMemo(() => folders.filter((folder) => !unhelpful.includes(folder.id)).slice(0, 8), [folders, unhelpful]);
  const listed = useMemo(() => [...(showFolders ? suggested : []), ...(showFiles ? shown : [])], [suggested, shown, showFolders, showFiles]);
  const names = useNames(listed, about.rootFolderId);
  const { selected, setSelected, clear, picked, select, anchor, setAnchor, cursor, setCursor } = usePicking(listed);
  const where = (file: DriveFile) => {
    const parent = file.parents?.[0];
    if (parent === about.rootFolderId) return t("nav.myDrive");
    return (parent && names.get(parent)) ?? (file.ownedByMe ? "" : t("nav.sharedWithMe"));
  };
  const openMenu = (file: DriveFile, x: number, y: number) =>
    setMenu({
      items: [
        ...fileMenu(selected.has(file.id) ? picked : [file], actions, {
          into,
          elsewhere: true, asksToSign: about.leafenCanRequestSignatures,
          showDetails: (_file, tab, part) => (setDetailsTab(tab ?? "details"), setDetailsPart(part ?? null), setDetailsOpen(true)),
          colors: about.folderColorPalette,
        }),
        { label: t("dialog.notHelpful"), onSelect: () => notHelpful(selected.has(file.id) ? picked : [file]) },
      ],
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
      onClick={(event) => event.target === event.currentTarget && clear()}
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
      <SetupCards />
      <div className="view-head">
        <h1 className="view-title">{t("home.welcome")}</h1>
        <div className="view-tools">
          <DetailsButton />
        </div>
      </div>
      {picked.length > 0 && <SelectionBar files={picked} onClear={clear} onMore={(x, y) => openMenu(picked[0], x, y)} />}
      {suggested.length > 0 && (
        <section>
          <button className="section-toggle" onClick={() => setShowFolders(!showFolders)} aria-expanded={showFolders}>
            <Icon name={showFolders ? "down" : "right"} size={18} /> {t("home.suggestedFolders")}
          </button>
          {showFolders && (
            <div className="folder-cards" role="grid" aria-label={t("home.suggestedFolders")}>
              {suggested.map((folder) => (
                <div
                  key={folder.id}
                  role="gridcell"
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
                    {folder.parents?.[0] !== about.rootFolderId && where(folder) && <span className="folder-card-place">{t("home.location", { place: where(folder) })}</span>}
                  </span>
                  <button className="icon-button small" aria-label={t("row.more")} onClick={(event) => (event.stopPropagation(), openMenu(folder, event.clientX, event.clientY))}>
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
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" />}
    </div>
  );
}
