// The line of a file's menu that puts it in a workspace, as the original's:
// the person's workspaces, those that hold it already dimmed, and a new one.
import { FOLDER, type DriveFile, type Workspace } from "../api";
import { t } from "../i18n";
import type { MenuItem } from "../Menu";

/** How many files a workspace holds, as the original's. */
export const WORKSPACE_MOST = 25;

export type IntoWorkspaces = { workspaces: Workspace[]; add: (files: DriveFile[], workspace: Workspace) => void; make: (files: DriveFile[]) => void };

/** Folders go in none. */
export function workspaceLine(files: DriveFile[], into: IntoWorkspaces | null | undefined): MenuItem[] {
  if (!into || files.some((file) => file.mimeType === FOLDER)) return [];
  const lines = into.workspaces.map((workspace): MenuItem => {
    const there = files.every((file) => workspace.fileIds.includes(file.id));
    const full = workspace.fileCount >= WORKSPACE_MOST;
    const hint = there ? t("workspaces.there") : full ? t("workspaces.used", { count: workspace.fileCount, most: WORKSPACE_MOST }) : undefined;
    return { label: workspace.name, disabled: there || full, hint, onSelect: () => into.add(files, workspace) };
  });
  const line: MenuItem = {
    label: t("menu.addToWorkspace"), icon: "plus",
    items: [...lines, ...(lines.length ? (["separator"] as MenuItem[]) : []), { label: t("menu.newWorkspace"), onSelect: () => into.make(files) }],
  };
  return [line];
}
