import { useEffect, useState } from "react";
import { api } from "@/api";
import type { Session } from "@/types";
import { appComputerMark } from "./appComputerMark";
import { canChooseServerFolder, chooseServerFolder, listSyncFolders, type SyncFolder } from "./deviceFolder";
import { isPackagedClient } from "./packagedClient";

/** Whether "폴더 선택…" opens a folder dialog the server can write to, and the cloud drives' folders offered first. */
export type ServerFolders = { chooses: boolean; folders: SyncFolder[] };

const NONE: ServerFolders = { chooses: false, folders: [] };
const SERVICES = new Set<string>(["google-drive", "icloud-drive", "dropbox", "onedrive"]);

function isSyncFolder(folder: { service: string; account: string; path: string }): folder is SyncFolder {
  return SERVICES.has(folder.service) && typeof folder.account === "string" && typeof folder.path === "string" && folder.path !== "";
}

/**
 * The folders of the computer the server runs on, where a backup can go: in
 * the app's own window, the app's (deviceFolder.ts); in a browser the
 * desktop app opened on its own computer — where its settings open — the
 * app's too, through its server, which knows the browser by the app's mark
 * for that computer (appComputerMark.ts, internal/app/local_owner_folders.go).
 * Any other browser, or another server, has none: its folder is typed.
 */
async function readServerFolders(session: Session): Promise<ServerFolders> {
  if (isPackagedClient()) return { chooses: canChooseServerFolder(), folders: await listSyncFolders() };
  const computer = appComputerMark();
  if (!computer) return NONE;
  const answer = await api.thisComputerFolders(session, computer).catch(() => null);
  if (!answer) return NONE;
  return { chooses: answer.chooses === true, folders: Array.isArray(answer.cloudFolders) ? answer.cloudFolders.filter(isSyncFolder) : [] };
}

// One read for the settings' parts that show them, per account.
let read: { userId: string; answer: Promise<ServerFolders> } | null = null;

function serverFolders(session: Session): Promise<ServerFolders> {
  if (read?.userId !== session.user.id) read = { userId: session.user.id, answer: readServerFolders(session).catch(() => NONE) };
  return read.answer;
}

/** The server's folders on its computer, NONE until read. */
export function useServerFolders(session: Session): ServerFolders {
  const [folders, setFolders] = useState<ServerFolders>(NONE);
  useEffect(() => {
    let live = true;
    void serverFolders(session).then((found) => { if (live) setFolders(found); });
    return () => { live = false; };
  }, [session]);
  return folders;
}

/**
 * Asks for a folder with the dialog of the computer the server runs on —
 * brought in front there by the app, for a browser — and answers the one
 * picked, or null when the person closed it.
 */
export async function chooseFolderForServer(session: Session, title: string): Promise<string | null> {
  if (isPackagedClient()) return chooseServerFolder(title);
  const answer = await api.chooseThisComputerFolder(session, appComputerMark(), title);
  return answer.folder || null;
}
