// What a person does with a workspace, from the workspaces' page and from the
// window it is seen in over any other: naming it anew, hiding it, deleting it
// once asked; and putting files in one from their menu, as the original's.
import { useEffect, useState } from "react";
import { api, type DriveFile, type Workspace } from "../api";
import { Dialog, PromptDialog } from "../dialogs/Dialog";
import { eachItem, told } from "../files/each";
import type { IntoWorkspaces } from "../files/workspaceLine";
import { t } from "../i18n";
import { useDrive } from "../state";
import { WorkspaceWindow } from "./WorkspaceWindow";

/** `then` is what follows once it is done: the window seen again, or the page. */
export function useWorkspaceDeeds() {
  const { openDialog, closeDialog, notify, refresh, fail } = useDrive();
  const deeds = {
    rename(workspace: Workspace, then?: (renamed: Workspace) => void) {
      openDialog(
        <PromptDialog wide title={t("workspaces.rename")} initial={workspace.name} action={t("dialog.ok")}
          onSubmit={async (name) => {
            const renamed = await api.updateWorkspace(workspace.id, { name });
            refresh();
            return then && (() => then(renamed));
          }} />,
      );
    },
    hide(workspace: Workspace, then?: () => void) {
      void api.updateWorkspace(workspace.id, { hidden: !workspace.hidden }).then(() => (refresh(), then?.()), fail);
    },
    remove(workspace: Workspace, then?: () => void) {
      openDialog(
        <Dialog
          wide="fit"
          title={t("workspaces.deleteTitle", { name: workspace.name })}
          actions={
            <>
              <button className="text-button" onClick={closeDialog}>{t("dialog.cancel")}</button>
              <button
                className="text-button primary"
                onClick={() => void api.deleteWorkspace(workspace.id).then(() => (closeDialog(), then?.(), notify(t("workspaces.deleted")), refresh()), (error: unknown) => (closeDialog(), fail(error)))}
              >
                {t("workspaces.deleteButton")}
              </button>
            </>
          }
        >
          <p className="dialog-text">{t("workspaces.deleteBody")}</p>
        </Dialog>,
      );
    },
    /** Shows a workspace in its window over the page, whichever it is: at once as `known` has it, where it is known. */
    see(id: string, known?: Workspace) {
      openDialog(<SeenWorkspace id={id} known={known} />);
    },
  };
  return deeds;
}

function SeenWorkspace({ id, known }: { id: string; known?: Workspace }) {
  const { closeDialog, tick, fail } = useDrive();
  const deeds = useWorkspaceDeeds();
  const [workspace, setWorkspace] = useState<Workspace | null>(known ?? null);
  useEffect(() => {
    let live = true;
    api.workspaces(true).then(({ workspaces }) => {
      if (!live) return;
      const found = workspaces.find((one) => one.id === id);
      if (found) setWorkspace(found);
      else closeDialog();
    }, (error: unknown) => live && (closeDialog(), fail(error)));
    return () => {
      live = false;
    };
  }, [id, tick]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!workspace) return null;
  const again = (renamed: Workspace) => deeds.see(id, renamed);
  return <WorkspaceWindow workspace={workspace} onClose={closeDialog} onRename={() => deeds.rename(workspace, again)} onHide={() => deeds.hide(workspace)} onDelete={() => deeds.remove(workspace)} />;
}

// The person's workspaces as every list's menus name them, asked for once for what is on the page.
let asked: { tick: number; answer: Promise<Workspace[]> } | null = null;

/** The workspaces files go into from their menu, where the person shows workspaces at all. */
export function useIntoWorkspaces(): IntoWorkspaces | null {
  const { settings, tick, openDialog, notify, refresh, fail } = useDrive();
  const { see } = useWorkspaceDeeds();
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  useEffect(() => {
    if (!settings.showWorkspaces) return;
    let live = true;
    if (asked?.tick !== tick) asked = { tick, answer: api.workspaces().then((answer) => answer.workspaces) };
    asked.answer.then((found) => live && setWorkspaces(found), () => undefined);
    return () => {
      live = false;
    };
  }, [settings.showWorkspaces, tick]);
  if (!settings.showWorkspaces) return null;
  return {
    workspaces,
    async add(files: DriveFile[], workspace: Workspace) {
      const { done, failed } = await eachItem(files, (file) => api.addToWorkspace(workspace.id, file.id));
      refresh();
      if (!done.length) return fail(failed[0].error);
      notify(told(t("workspaces.added"), failed));
    },
    make(files: DriveFile[]) {
      openDialog(
        <PromptDialog
          title={t("dialog.newWorkspace")}
          initial={t("workspaces.untitled")}
          action={t("dialog.create")}
          onSubmit={async (name) => {
            const made = await api.createWorkspace(name);
            const { done } = await eachItem(files, (file) => api.addToWorkspace(made.id, file.id));
            notify(t("workspaces.createdWith", { count: files.length, done: done.length }));
            refresh();
            // Its window at once as the last file put in it left it, the list of workspaces read after.
            return () => see(made.id, done.at(-1)?.result ?? made);
          }}
        />,
      );
    },
  };
}
