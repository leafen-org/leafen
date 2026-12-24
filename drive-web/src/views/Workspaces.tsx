// Workspaces: a card that asks to make the first, and once there are some, a
// button to make another over a card for each — its name, its files, a way to
// see it whole — with the hidden ones folded below. A workspace is seen in a
// window over the page (WorkspaceWindow.tsx).
import { useState } from "react";
import { api, type Workspace } from "../api";
import { PromptDialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { Icon, KindIcon } from "../icons";
import { Menu, type MenuItem } from "../Menu";
import { go } from "../router";
import { DetailsButton } from "../shell/DetailsButton";
import { pointOf } from "../shell/pointOf";
import { ViewList, ViewTop } from "../shell/View";
import { useDrive } from "../state";
import { shownKind } from "../format";
import { useWorkspaceDeeds } from "./workspaceDeeds";
import { changedWhen, useWorkspaceFileMenu, WorkspaceWindow } from "./WorkspaceWindow";
import { useWorkspaceFiles, useWorkspaces } from "./workspacesShown";
import "./workspaces.css";

/** The page, and the workspace whose window is open over it, named by the address. */
export function Workspaces({ opened = null }: { opened?: string | null }) {
  const { openDialog, notify, refresh } = useDrive();
  const all = useWorkspaces();
  const [showHidden, setShowHidden] = useState(false);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const open = (id: string | null) => go(id ? `/drive/workspaces/${id}` : "/drive/workspaces");
  const create = () =>
    openDialog(
      <PromptDialog
        title={t("dialog.newWorkspace")}
        initial={t("workspaces.untitled")}
        action={t("dialog.create")}
        onSubmit={async (name) => {
          const made = await api.createWorkspace(name);
          notify(t("workspaces.created"));
          refresh();
          return () => open(made.id);
        }}
      />,
    );
  const { rename, hide, remove } = useWorkspaceDeeds();
  const menuFor = (workspace: Workspace): MenuItem[] => [
    { label: t("workspaces.renameShort"), onSelect: () => rename(workspace) },
    { label: workspace.hidden ? t("workspaces.show") : t("workspaces.hide"), onSelect: () => hide(workspace) },
    { label: t("workspaces.delete"), onSelect: () => remove(workspace, () => open(null)) },
  ];
  const visible = (all ?? []).filter((workspace) => !workspace.hidden);
  const hidden = (all ?? []).filter((workspace) => workspace.hidden);
  const shown = all?.find((workspace) => workspace.id === opened) ?? null;
  const card = (workspace: Workspace) => (
    <WorkspaceCard key={workspace.id} workspace={workspace} onMenu={(at) => setMenu({ items: menuFor(workspace), ...at })} onOpen={() => open(workspace.id)} />
  );
  return (
    <div className="file-view workspaces">
      <ViewTop>
        <div className="view-head">
          <h1 className="view-title">{t("workspaces.title")}</h1>
          {/* The details beside, and no layout to choose. */}
          <div className="view-tools">
            <DetailsButton />
          </div>
        </div>
      </ViewTop>
      <ViewList>
        {all === null ? (
          <div className="muted pad">{t("app.loading")}</div>
        ) : visible.length ? (
          <>
            <button className="outline-button workspace-make" onClick={create}>
              {t("workspaces.create")}
            </button>
            <div className="workspace-cards">{visible.map(card)}</div>
          </>
        ) : (
          <div className="workspace-cards">
            <div className="workspace-card create">
              <div className="workspace-art" aria-hidden />
              <div className="setup-title">{t("workspaces.emptyTitle")}</div>
              <div className="muted">{t("workspaces.emptyBody")}</div>
              <button className="outline-button" onClick={create}>
                {t("workspaces.create")}
              </button>
            </div>
          </div>
        )}
        {/* The hidden ones always have their row, saying so when there are none. */}
        {all !== null && (
          <section className="hidden-workspaces">
            <div className="hidden-workspaces-head">
              <h2>{t("workspaces.hidden")}</h2>
              <button className="icon-button" aria-label={t("workspaces.hiddenToggle")} aria-expanded={showHidden} onClick={() => setShowHidden(!showHidden)}>
                <Icon name={showHidden ? "up" : "down"} />
              </button>
            </div>
            {showHidden && (hidden.length ? (
              <div className="workspace-cards">{hidden.map(card)}</div>
            ) : (
              <div className="hidden-workspaces-none">
                <h3>{t("workspaces.hiddenNone")}</h3>
                <p>{t("workspaces.hiddenNoneBody")}</p>
              </div>
            ))}
          </section>
        )}
      </ViewList>
      {shown && <WorkspaceWindow workspace={shown} onClose={() => open(null)} onRename={() => rename(shown)} onHide={() => hide(shown)} onDelete={() => remove(shown, () => open(null))} />}
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} />}
    </div>
  );
}

/** A workspace's card: its name and menu, its files each with theirs, and a way to see it whole. */
function WorkspaceCard({ workspace, onMenu, onOpen }: { workspace: Workspace; onMenu: (at: { x: number; y: number }) => void; onOpen: () => void }) {
  const files = useWorkspaceFiles(workspace.id);
  const [menu, setMenu] = useState<{ items: MenuItem[]; x: number; y: number } | null>(null);
  const fileMenuOf = useWorkspaceFileMenu(workspace.id);
  return (
    <div className="workspace-card">
      <div className="workspace-card-head">
        <span className="grow setup-title">{workspace.name}</span>
        <button className="icon-button small" aria-label={t("workspaces.actions")} onClick={(event) => onMenu(pointOf(event))}>
          <Icon name="more" size={20} />
        </button>
      </div>
      <div className="workspace-card-files">
        {files?.length === 0 && <p className="muted">{t("workspaces.noFiles")}</p>}
        {files?.slice(0, 5).map((file) => (
          <div key={file.id} className="workspace-card-file">
            <KindIcon kind={shownKind(file)} color={file.folderColorRgb} />
            <span className="workspace-file-said">
              <span className="file-name">{file.name}</span>
              <span className="muted">{changedWhen(file.modifiedTime)}</span>
            </span>
            <button className="icon-button small" aria-label={t("row.more")} onClick={(event) => setMenu({ items: fileMenuOf(file), ...pointOf(event) })}>
              <Icon name="more" size={20} />
            </button>
          </div>
        ))}
      </div>
      <button className="outline-button workspace-see" onClick={onOpen}>
        {t("workspaces.see")}
      </button>
      {menu && <Menu items={menu.items} x={menu.x} y={menu.y} onClose={() => setMenu(null)} className="item-menu" />}
    </div>
  );
}
