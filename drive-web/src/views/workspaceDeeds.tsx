// What a person does with a workspace, from the workspaces' page and from the
// window it is seen in over any other: naming it anew, hiding it, deleting it
// once asked; and putting files in one from their menu, as the original's.
import { useEffect, useRef, useState } from "react";
import { api, type DriveFile, type Workspace, type WorkspaceChange } from "../api";
import { Dialog, PromptDialog } from "../dialogs/Dialog";
import { eachItem, told } from "../files/each";
import type { IntoWorkspaces } from "../files/workspaceLine";
import { t } from "../i18n";
import { useDrive } from "../state";
import { WorkspaceWindow } from "./WorkspaceWindow";
import { shownWorkspaces, useWorkspaceFilesDeeds, useWorkspaces } from "./workspacesShown";

/** `then` is what follows once it is done: the window seen again, or the page. */
export function useWorkspaceDeeds() {
  const { openDialog, closeDialog, notify, refresh, refreshAside, fail } = useDrive();
  // Shown as it is asked, before the server has it.
  const change = (workspace: Workspace, now: Pick<WorkspaceChange, "name" | "hidden">) =>
    void shownWorkspaces.change(workspace, now, () => api.updateWorkspace(workspace.id, now)).catch(fail).finally(refreshAside);
  const deeds = {
    rename(workspace: Workspace, then?: (renamed: Workspace) => void) {
      openDialog(
        <PromptDialog wide title={t("workspaces.rename")} initial={workspace.name} action={t("dialog.ok")}
          onSubmit={async (name) => {
            if (name !== workspace.name) change(workspace, { name });
            return then && (() => then({ ...workspace, name }));
          }} />,
      );
    },
    hide(workspace: Workspace) {
      change(workspace, { hidden: !workspace.hidden });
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
                onClick={(event) => {
                  // Deleted once the server says so: the button shows it was pressed meanwhile.
                  event.currentTarget.disabled = true;
                  void api.deleteWorkspace(workspace.id).then(
                    () => (shownWorkspaces.gone(workspace.id), closeDialog(), then?.(), notify(t("workspaces.deleted")), refresh()),
                    (error: unknown) => (closeDialog(), fail(error)),
                  );
                }}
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
  const { closeDialog } = useDrive();
  const deeds = useWorkspaceDeeds();
  const all = useWorkspaces();
  const found = all?.find((one) => one.id === id);
  // One just made may not be among those read yet; one that was and is no more is gone.
  const listed = useRef(false);
  if (found) listed.current = true;
  const workspace = found ?? (listed.current ? undefined : known);
  const gone = !workspace && all !== null;
  useEffect(() => void (gone && closeDialog()), [gone]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!workspace) return null;
  const again = (renamed: Workspace) => deeds.see(id, renamed);
  return <WorkspaceWindow workspace={workspace} onClose={closeDialog} onRename={() => deeds.rename(workspace, again)} onHide={() => deeds.hide(workspace)} onDelete={() => deeds.remove(workspace)} />;
}

// The person's workspaces as every list's menus name them, asked for once for what is on the page.
let asked: { when: string; answer: Promise<Workspace[]> } | null = null;

/** The workspaces files go into from their menu, where the person shows workspaces at all. */
export function useIntoWorkspaces(): IntoWorkspaces | null {
  const { settings, tick, aside, openDialog, notify, refresh, fail } = useDrive();
  const when = `${tick} ${aside}`;
  const { see } = useWorkspaceDeeds();
  const { put } = useWorkspaceFilesDeeds();
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  useEffect(() => {
    if (!settings.showWorkspaces) return;
    let live = true;
    if (asked?.when !== when) asked = { when, answer: api.workspaces().then((answer) => answer.workspaces) };
    asked.answer.then((found) => live && setWorkspaces(found), () => undefined);
    return () => {
      live = false;
    };
  }, [settings.showWorkspaces, when]);
  useEffect(() => shownWorkspaces.edits.listen((edit) => setWorkspaces((now) => edit(now, "", false) ?? now)), []);
  if (!settings.showWorkspaces) return null;
  return {
    workspaces: workspaces.filter((workspace) => !workspace.hidden),
    async add(files: DriveFile[], workspace: Workspace) {
      const { done, failed } = await put(workspace.id, files);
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
