// One workspace, shown over the workspaces' page: its name with a menu, how
// many of its 25 files it holds, its files with when each was last changed,
// each with the file's menu ending in taking it out; files are added from a
// panel at the window's right, the person's recent files first.
import { useMemo, useState } from "react";
import { serviceIconSrcSet, serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { api, quoted, SHORTCUT, type DriveFile, type Workspace } from "../api";
import { useDialogKeyboard } from "../dialogs/dialogKeyboard";
import { useActions } from "../files/actions";
import { dateGroup } from "../files/dateGroups";
import { told } from "../files/each";
import { fileMenu } from "../files/fileMenu";
import { ListEnd, usePages } from "../files/pages";
import { kindName, searchKinds, searchTerms, writeSearch } from "../files/searchQuery";
import { Thumbnail } from "../files/Thumbnail";
import { WORKSPACE_MOST } from "../files/workspaceLine";
import { formatWhen, shownKind } from "../format";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { kindsInParts, parted } from "../menuOrder";
import { useEscape } from "../share/parts";
import { pointOf } from "../shell/pointOf";
import { useDrive } from "../state";
import { useIntoWorkspaces } from "./workspaceDeeds";
import { useWorkspaceFiles, useWorkspaceFilesDeeds } from "./workspacesShown";

export function WorkspaceWindow({ workspace, onClose, onRename, onHide, onDelete }: {
  workspace: Workspace; onClose: () => void; onRename: () => void; onHide: () => void; onDelete: () => void;
}) {
  const { fail, notify } = useDrive();
  const keyboard = useDialogKeyboard();
  const actions = useActions();
  const rowMenu = useWorkspaceFileMenu(workspace.id);
  const files = useWorkspaceFiles(workspace.id);
  const { put } = useWorkspaceFilesDeeds();
  const [adding, setAdding] = useState(false);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  useEscape(() => (menu ? setMenu(null) : adding ? setAdding(false) : onClose()));
  const count = files?.length ?? workspace.fileCount;
  const title: MenuItem[] = [
    { label: t("workspaces.renameShort"), onSelect: onRename },
    { label: workspace.hidden ? t("workspaces.show") : t("workspaces.hide"), onSelect: onHide },
    { label: t("workspaces.delete"), onSelect: onDelete },
  ];
  const add = async (picked: DriveFile[]) => {
    setAdding(false);
    const { done, failed } = await put(workspace.id, picked);
    if (done.length) notify(told(t("workspaces.added"), failed));
    else if (failed.length) fail(failed[0].error);
  };
  return (
    <div className={`scrim${adding ? " workspace-adding" : ""}`} onMouseDown={(event) => event.target === event.currentTarget && !adding && onClose()}>
      <div className="workspace-window" {...keyboard} aria-labelledby={undefined} aria-label={workspace.name}>
        <header className="workspace-window-head">
          <div className="grow">
            <h2>
              {workspace.name}
              <button className="icon-button small" aria-label={t("workspaces.actions")} onClick={(event) => setMenu({ items: title, ...pointOf(event, 12) })}>
                <Icon name="down" size={20} />
              </button>
            </h2>
            <p className="muted">{t("workspaces.used", { count, most: WORKSPACE_MOST })}</p>
          </div>
          {Boolean(files?.length) && (
            <button className="text-button primary-text" disabled={count >= WORKSPACE_MOST} onClick={() => setAdding(true)}>
              {t("workspaces.addFiles")}
            </button>
          )}
        </header>
        <div className="workspace-window-body">
          {files === null ? (
            <p className="muted pad">{t("app.loading")}</p>
          ) : files.length === 0 ? (
            <div className="workspace-window-empty">
              <p>{t("workspaces.addFirst")}</p>
              <button className="pill-button primary" disabled={adding} autoFocus onClick={() => setAdding(true)}>
                {t("workspaces.addFiles")}
              </button>
            </div>
          ) : (
            <div className="workspace-window-list" role="grid" aria-label={workspace.name}>
              <div className="workspace-window-row head" role="row">
                <span role="columnheader">{t("column.name")}</span>
                <span role="columnheader">{t("workspaces.lastModified")}</span>
              </div>
              {files.map((file) => (
                <div key={file.id} className="workspace-window-row" role="row" onDoubleClick={() => actions.open(file)}
                  onContextMenu={(event) => (event.preventDefault(), setMenu({ items: rowMenu(file), x: event.clientX, y: event.clientY }))}>
                  <span className="workspace-file" role="gridcell">
                    <KindIcon kind={shownKind(file)} color={file.folderColorRgb} />
                    <span className="workspace-file-said">
                      <span className="file-name">{file.name}</span>
                      <span className="muted">{changedWhen(file.modifiedTime)}</span>
                    </span>
                  </span>
                  <span role="gridcell">{formatWhen(file.modifiedTime)} {file.lastModifyingUser?.me ? t("owner.me") : (file.lastModifyingUser?.displayName ?? "")}</span>
                  <button className="icon-button small" aria-label={t("row.more")} onClick={(event) => setMenu({ items: rowMenu(file), ...pointOf(event) })}>
                    <Icon name="more" size={20} />
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>
        <footer className="workspace-window-foot">
          <button className="text-button primary-text" onClick={onClose}>
            {t("workspaces.done")}
          </button>
        </footer>
      </div>
      {adding && <AddToWorkspace room={WORKSPACE_MOST - count} onClose={() => setAdding(false)} onAdd={(picked) => void add(picked)} />}
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" />}
    </div>
  );
}

/** A file's menu in a workspace: the file's own, its trash given way to taking it out of the workspace. */
export function useWorkspaceFileMenu(workspaceId: string): (file: DriveFile) => MenuItem[] {
  const { about, fail, notify, setDetailsOpen, setDetailsTab, setDetailsPart } = useDrive();
  const actions = useActions();
  const { takeOut } = useWorkspaceFilesDeeds();
  const into = useIntoWorkspaces();
  return (file) =>
    fileMenu([file], actions, {
      into, colors: about.folderColorPalette, elsewhere: true, asksToSign: about.leafenCanRequestSignatures,
      showDetails: (_file, tab, part) => (setDetailsTab(tab ?? "details"), setDetailsPart(part ?? null), setDetailsOpen(true)),
      instead: ["remove-from-workspace", {
        label: t("workspaces.remove"), icon: "close",
        onSelect: () => void takeOut(workspaceId, [file]).then(({ failed }) => (failed.length ? fail(failed[0].error) : notify(t("workspaces.removed")))),
      }],
    });
}

/** "Changed today", "changed yesterday" or "changed on 3 Dec", said under a workspace's file. */
export function changedWhen(iso: string | undefined): string {
  const group = dateGroup(iso);
  return group === t("group.today") ? t("workspaces.changedToday") : t("workspaces.changedOn", { when: formatWhen(iso) });
}

type Place = "recent" | "mine" | "shared" | "starred";
const places: Place[] = ["recent", "mine", "shared", "starred"];
const placeNames: Record<Place, Parameters<typeof t>[0]> = { recent: "drives.pickRecent", mine: "nav.myDrive", shared: "nav.sharedWithMe", starred: "nav.starred" };
const placeTerms: Record<Place, string> = { recent: "", mine: " and 'me' in owners", shared: " and sharedWithMe = true", starred: " and starred = true" };

/** The panel at the window's right whose files are added: where and of what kind, as rows or tiles by day, a bar taking those picked. */
function AddToWorkspace({ room, onClose, onAdd }: { room: number; onClose: () => void; onAdd: (files: DriveFile[]) => void }) {
  const { about, fail } = useDrive();
  const keyboard = useDialogKeyboard();
  const [place, setPlace] = useState<Place>("recent");
  const [kind, setKind] = useState<string | undefined>();
  const [layout, setLayout] = useState<"list" | "grid">("list");
  const [searching, setSearching] = useState(false);
  const [words, setWords] = useState("");
  const [picked, setPicked] = useState<DriveFile[]>([]);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const kindTerm = kind ? searchTerms(writeSearch({ words: "", type: kind }, about.rootFolderId), []).join(" and ") : "";
  const query = ["trashed = false", `mimeType != 'application/vnd.google-apps.folder'`, ...(kindTerm ? [kindTerm] : []), ...(words.trim() ? [`name contains '${words.trim().replace(/\\/g, "\\\\").replace(/'/g, "\\'")}'`] : []),
    // Among the recent is no file the person took out of their views, found by its name still, and one opened by its shortcut is there itself.
    ...(place === "recent" && !words.trim() ? [`mimeType != ${quoted(SHORTCUT)}`, "removedByMe = false"] : [])].join(" and ") + placeTerms[place];
  const { items, more } = usePages((token) => api.list(query, "recency desc", token).then((answer) => ({ items: answer.files, next: answer.nextPageToken })), query, 0, fail);
  const groups = useMemo(() => {
    const all: { name: string; files: DriveFile[] }[] = [];
    for (const file of items ?? []) {
      const name = dateGroup(file.viewedByMeTime ?? file.modifiedTime);
      if (all[all.length - 1]?.name === name) all[all.length - 1].files.push(file);
      else all.push({ name, files: [file] });
    }
    return all;
  }, [items]);
  const placeItems: MenuItem[] = places.map((each) => ({ label: t(placeNames[each]), checked: place === each, onSelect: () => setPlace(each) }));
  const kindItems = parted(kindsInParts(searchKinds.filter((each) => each !== "folder"))
    .map((part) => part.map((each) => ({ label: kindName(each), checked: kind === each, onSelect: () => setKind(kind === each ? undefined : each) }))));
  const pick = (file: DriveFile) =>
    setPicked((now) => (now.some((one) => one.id === file.id) ? now.filter((one) => one.id !== file.id) : now.length < room ? [...now, file] : now));
  return (
    <div className="workspace-add" {...keyboard} aria-labelledby={undefined} aria-label={t("workspaces.addTitle")} onMouseDown={(event) => event.stopPropagation()}>
      <header className="workspace-add-head">
        <img src={serviceIconUrl("drive", 24)} srcSet={serviceIconSrcSet("drive", 24)} alt="" width={24} height={24} />
        <h2 className="grow">{t("workspaces.addTitle")}</h2>
        <button className="icon-button" aria-label={t("dialog.close")} onClick={onClose}>
          <Icon name="close" size={24} />
        </button>
      </header>
      <div className="workspace-add-chips">
        {searching ? (
          <input className="text-field" autoFocus value={words} placeholder={t("drives.pictureSearch")} aria-label={t("drives.pictureSearch")} onChange={(event) => setWords(event.target.value)} />
        ) : (
          <button className="icon-button" aria-label={t("drives.pictureSearch")} onClick={() => setSearching(true)}>
            <Icon name="search" size={20} />
          </button>
        )}
        <button className="chip on" onClick={(event) => setMenu({ ...pointOf(event, 16), items: placeItems })}>
          <Icon name="check" size={16} /> {t(placeNames[place])} <Icon name="down" size={16} />
        </button>
        <button className={`chip${kind ? " on" : ""}`} onClick={(event) => setMenu({ ...pointOf(event, 16), items: kindItems })}>
          {kind ? kindName(kind) : t("workspaces.kind")} <Icon name="down" size={16} />
        </button>
      </div>
      <div className="workspace-add-views segmented" role="radiogroup" aria-label={t("view.layout")}>
        {(["list", "grid"] as const).map((each) => (
          <button key={each} role="radio" aria-checked={layout === each} aria-label={t(each === "list" ? "drives.pickList" : "drives.pickGrid")} onClick={() => setLayout(each)}>
            <Icon name={each} size={18} />
          </button>
        ))}
      </div>
      <div className={`workspace-add-found ${layout}`} role="listbox" aria-multiselectable aria-label={t("workspaces.addTitle")}>
        {layout === "list" && <div className="workspace-add-colhead">{t("column.name")}</div>}
        {items === null && <p className="muted pad">{t("app.loading")}</p>}
        {groups.map((group) => (
          <section key={group.name}>
            <h3>{group.name}</h3>
            <div className="workspace-add-items">
              {group.files.map((file) => (
                <button key={file.id} role="option" aria-selected={picked.some((one) => one.id === file.id)} className="workspace-add-item" onClick={() => pick(file)}>
                  {layout === "grid" ? (
                    <span className="workspace-add-thumb"><Thumbnail file={file} size={48} /></span>
                  ) : (
                    // In rows a picture shows itself, any other file its kind.
                    <span className="workspace-add-icon">{file.mimeType.startsWith("image/") ? <Thumbnail file={file} size={20} /> : <KindIcon kind={shownKind(file)} />}</span>
                  )}
                  <span className="workspace-add-name">
                    <span className="file-name">{file.name}</span>
                    {file.shared && <Icon name="people" size={16} />}
                  </span>
                </button>
              ))}
            </div>
          </section>
        ))}
        {items && <ListEnd more={more} />}
      </div>
      {picked.length > 0 && (
        <footer className="workspace-add-picked">
          <button className="icon-button" aria-label={t("drives.unpick")} onClick={() => setPicked([])}>
            <Icon name="close" size={24} />
          </button>
          <span className="grow">{t("drives.pickedCount", { count: picked.length })}</span>
          <button className="share-pill filled" onClick={() => onAdd(picked)}>
            {t("workspaces.insert")}
          </button>
        </footer>
      )}
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} />}
    </div>
  );
}
