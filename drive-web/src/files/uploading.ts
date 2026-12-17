// Files on their way into a folder: each goes up under its name, or as a new
// version of the file it takes the place of; a folder keeps its folders,
// each made, or found and added to, before its files go in.
import { api, FOLDER, type DriveFile } from "../api";
import type { Sent } from "./dropped";
import { freeNames, itemsNamed, replaceable } from "./uploadOptions";
import { folderUpload, queueUpload, type FolderGoing } from "./uploads";

type Going = {
  refresh: () => void;
  fail: (error: unknown) => void;
  /** Asks what to do with the names met: the one file or folder, or undefined for several. */
  ask: (one: { name: string; folder: boolean } | undefined, go: (replace: boolean) => void) => void;
};

/** Puts files in line to go into a folder, asking about the names that are there already. */
export function uploadInto(sent: Sent, parent: string, going: Going): void {
  const alone = sent.files.filter(({ path }) => !path.includes("/")).map(({ file }) => file);
  const tops = new Map<string, Sent>();
  const top = (path: string) => {
    const name = path.split("/")[0];
    const known = tops.get(name) ?? { files: [], folders: [] };
    tops.set(name, known);
    return known;
  };
  for (const one of sent.files) if (one.path.includes("/")) top(one.path).files.push(one);
  for (const path of sent.folders) top(path).folders.push(path);
  void (async () => {
    const there = await itemsNamed([...alone.map((file) => file.name), ...tops.keys()], parent);
    const metFiles = alone.filter((file) => there.has(file.name));
    const metFolders = [...tops.keys()].filter((name) => there.has(name));
    for (const file of alone) if (!there.has(file.name)) queueUpload({ file, parent }, going.refresh);
    for (const [name, inside] of tops) if (!there.has(name)) void uploadTree(inside, parent, name, null, going);
    const met = [...metFiles.map((file) => file.name), ...metFolders];
    if (!met.length) return;
    going.ask(met.length === 1 ? { name: met[0], folder: metFolders.length === 1 } : undefined, (replace) => {
      void (async () => {
        // What can't take the other's place — a folder's name a file has, a
        // file one may not change — is kept beside it.
        const takes = (name: string, folder: boolean) => {
          const item = there.get(name);
          return replace && item && replaceable(item, folder) ? item : null;
        };
        const fileNames = await freeNames(metFiles.filter((file) => !takes(file.name, false)).map((file) => file.name), parent, false);
        const folderNames = await freeNames(metFolders.filter((name) => !takes(name, true)), parent, true);
        for (const file of metFiles) {
          const item = takes(file.name, false);
          queueUpload(item ? { file, replacing: item.id } : { file, parent, name: fileNames.get(file.name) }, going.refresh);
        }
        for (const name of metFolders) void uploadTree(tops.get(name) ?? { files: [], folders: [] }, parent, folderNames.get(name) ?? name, takes(name, true), going);
      })().catch(going.fail);
    });
  })().catch(going.fail);
}

/**
 * A folder's files with their folders, its top made under `name`, or `into`
 * the one there: in a folder that was there, a folder or a file with the
 * same name is added to or gets a new version, as its top was asked.
 */
async function uploadTree(sent: Sent, parent: string, name: string, into: DriveFile | null, going: Going): Promise<void> {
  type Place = { id: string; was: boolean };
  const line = folderUpload(name);
  const byFolder = new Map<string, File[]>();
  for (const { file, path } of sent.files) {
    const folder = path.split("/").slice(0, -1).join("/");
    byFolder.set(folder, [...(byFolder.get(folder) ?? []), file]);
  }
  for (const path of sent.folders) if (!byFolder.has(path)) byFolder.set(path, []);
  const folders = new Set<string>();
  for (const path of byFolder.keys()) for (let at = path.indexOf("/"); at > 0; at = path.indexOf("/", at + 1)) folders.add(path.slice(0, at));
  for (const path of byFolder.keys()) folders.add(path);
  for (const path of folders) if (!byFolder.has(path)) byFolder.set(path, []);
  // The top isn't counted among what is in it; made first, so an empty folder is there too.
  line.expect(sent.files.length + folders.size - 1, sent.files.reduce((sum, { file }) => sum + file.size, 0));
  const places = new Map<string, Promise<Place>>();
  const place = (path: string): Promise<Place> => {
    const known = places.get(path);
    if (known) return known;
    const slash = path.lastIndexOf("/");
    const making = (async (): Promise<Place> => {
      if (line.signal.aborted) throw new DOMException("", "AbortError");
      if (slash < 0) {
        const top = into ?? (await api.createFolder(name, parent));
        line.made(top);
        return { id: top.id, was: into !== null };
      }
      const above = await place(path.slice(0, slash));
      const own = path.slice(slash + 1);
      const there = above.was ? (await itemsNamed([own], above.id)).get(own) : undefined;
      const folder = there && there.mimeType === FOLDER ? { id: there.id, was: true } : { id: (await api.createFolder(own, above.id)).id, was: false };
      line.landed();
      return folder;
    })();
    places.set(path, making);
    // One that couldn't be made is tried anew.
    making.catch(() => places.delete(path));
    return making;
  };
  await Promise.all([...byFolder].map(([path, inside]) => fill(path, inside, place, line, going)));
  going.refresh();
}

/** Sends a folder's own files into it, once it is there; what can't go is the line's to send again. */
async function fill(path: string, files: File[], place: (path: string) => Promise<{ id: string; was: boolean }>, line: FolderGoing, going: Going): Promise<void> {
  let made = false;
  try {
    const folder = await place(path);
    made = true;
    const there = folder.was ? await itemsNamed(files.map((file) => file.name), folder.id) : new Map<string, DriveFile>();
    for (const file of files) {
      const item = there.get(file.name);
      queueUpload(item && replaceable(item, false) ? { file, replacing: item.id } : { file, parent: folder.id }, going.refresh, line);
    }
  } catch (error) {
    if (line.signal.aborted) return;
    line.failed(error, () => void fill(path, files, place, line, going), files.length + (made || !path.includes("/") ? 0 : 1));
  }
}
