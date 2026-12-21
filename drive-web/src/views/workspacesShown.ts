// The person's workspaces and their files as the screens show them, and what
// is done to them, shown wherever each is at once (shownThings.ts,
// files/shown.ts): their page, the window one is seen in, the files' menus.
import { useMemo } from "react";
import { usePages, type ListEdit } from "@leafen/shared-web/listPages";
import { api, type DriveFile, type Workspace } from "../api";
import { eachItem, type Each } from "../files/each";
import { fileEdits, keptFiles } from "../files/shown";
import { shownThings } from "../shownThings";
import { useDrive } from "../state";

export const shownWorkspaces = shownThings<Workspace>();
const shownWith = { keep: shownWorkspaces.kept, edits: shownWorkspaces.edits };
const filesWith = { keep: keptFiles, edits: fileEdits };

/** Every workspace of the person's, the hidden ones too, the last changed first; null until they are read. */
export function useWorkspaces(): Workspace[] | null {
  const { tick, aside, fail } = useDrive();
  return usePages(() => api.workspaces(true).then((answer) => ({ items: answer.workspaces })), "all", `${tick} ${aside}`, fail, shownWith).items;
}

const keyOf = (id: string) => `\nworkspace\n${id}`;

/** The files in a workspace, the last put in it first; null until they are read. */
export function useWorkspaceFiles(id: string): DriveFile[] | null {
  const { tick, aside, fail } = useDrive();
  return usePages(() => api.workspaceFiles(id).then((answer) => ({ items: answer.files })), keyOf(id), `${tick} ${aside}`, fail, filesWith).items;
}

/** An edit of one workspace's files alone. */
const within = (id: string, edit: (files: DriveFile[]) => DriveFile[]): ListEdit<DriveFile> => (files, key) => (key === keyOf(id) ? edit(files) : undefined);

async function changeFiles(id: string, files: DriveFile[], edit: (files: DriveFile[]) => DriveFile[], ask: (file: DriveFile) => Promise<unknown>): Promise<Each<DriveFile, unknown>> {
  const release = fileEdits.hold(within(id, edit));
  const outcome = await eachItem(files, ask);
  release();
  return outcome;
}

/** Puts files in a workspace, or takes them out of it: its files show so before the server has it. What was refused shows as the lists read again. */
export function useWorkspaceFilesDeeds() {
  const { refresh, refreshAside } = useDrive();
  return useMemo(() => {
    const then = (outcome: Each<DriveFile, unknown>) => ((outcome.failed.length ? refresh : refreshAside)(), outcome);
    const others = (files: DriveFile[], than: DriveFile[]) => files.filter((file) => !than.some((one) => one.id === file.id));
    return {
      put: (id: string, files: DriveFile[]) => changeFiles(id, files, (now) => [...[...files].reverse(), ...others(now, files)], (file) => api.addToWorkspace(id, file.id)).then(then),
      takeOut: (id: string, files: DriveFile[]) => changeFiles(id, files, (now) => others(now, files), (file) => api.removeFromWorkspace(id, file.id)).then(then),
    };
  }, [refresh, refreshAside]);
}
