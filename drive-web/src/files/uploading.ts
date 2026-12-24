// Files on their way into a folder: each goes up under its name, or as a new
// version of the file it takes the place of; a folder keeps its folders,
// each made, or found and added to, before its files go in.
import { shownFileName } from "@leafen/shared-web/fileNames";
import { api, FOLDER, type DriveFile } from "../api";
import { personNow } from "../asPerson";
import type { Sent } from "./dropped";
import { namesListedIn } from "./shown";
import { freeNames, itemsNamed, replaceable } from "./uploadOptions";
import { dropLine, fileLine, folderUpload, keepUploadsOf, nameLine, queueUpload, type FolderGoing } from "./uploads";

type Going = {
  refresh: () => void;
  fail: (error: unknown) => void;
  /** Asks what to do with the names met: the one file or folder, or undefined for several; answered null, they don't go. */
  ask: (one: { name: string; folder: boolean } | undefined, answer: (replace: boolean | null) => void) => void;
};

/** Puts files in line to go into a folder, asking about the names that are there already. */
export function uploadInto(sent: Sent, parent: string, going: Going): void {
  // All of it is theirs who chose it, however long the names take to ask about (asPerson.ts).
  const person = personNow();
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
  // Each has its line as it is chosen or dropped. One dropped whose name the list shows there already, the name as the drive
  // keeps it (shownFileName), is asked about first; one chosen in the browser's window waits on its line for the answer.
  const listed = sent.picked ? new Set<string>() : namesListedIn(parent);
  const fileLines = new Map(alone.filter((file) => !listed.has(shownFileName(file.name))).map((file) => [file, fileLine(file, person, parent)]));
  const folderLines = new Map([...tops.keys()].filter((name) => !listed.has(shownFileName(name))).map((name) => [name, folderUpload(name, person, parent)]));
  const inside = (name: string) => tops.get(name) ?? { files: [], folders: [] };
  void (async () => {
    const there = await itemsNamed([...alone.map((file) => file.name), ...tops.keys()], parent).catch((error: unknown) => {
      [...fileLines.values(), ...folderLines.values()].forEach(dropLine);
      throw error;
    });
    if (person !== personNow()) return keepUploadsOf(personNow());
    // What was canceled meanwhile neither goes nor is asked about.
    const files = alone.filter((file) => !fileLines.get(file)?.signal.aborted);
    const folders = [...tops.keys()].filter((name) => !folderLines.get(name)?.signal.aborted);
    const metFiles = files.filter((file) => there.has(file.name));
    const metFolders = folders.filter((name) => there.has(name));
    const metLines = [...metFiles.map((file) => fileLines.get(file)), ...metFolders.map((name) => folderLines.get(name))].filter((line) => line !== undefined);
    if (!sent.picked) metLines.forEach(dropLine);
    for (const file of files) if (!there.has(file.name)) queueUpload({ person, file, parent }, going.refresh, undefined, fileLines.get(file));
    for (const name of folders) if (!there.has(name)) void uploadTree(inside(name), parent, name, null, going, folderLines.get(name) ?? folderUpload(name, person, parent));
    const met = [...metFiles.map((file) => file.name), ...metFolders];
    if (!met.length) return;
    going.ask(met.length === 1 ? { name: met[0], folder: metFolders.length === 1 } : undefined, (replace) => {
      if (replace === null) return metLines.forEach(dropLine);
      void (async () => {
        // What can't take the other's place — a folder's name a file has, a
        // file one may not change — is kept beside it.
        const takes = (name: string, folder: boolean) => {
          const item = there.get(name);
          return replace && item && replaceable(item, folder) ? item : null;
        };
        const fileNames = await freeNames(metFiles.filter((file) => !takes(file.name, false)).map((file) => file.name), parent, false);
        const folderNames = await freeNames(metFolders.filter((name) => !takes(name, true)), parent, true);
        if (person !== personNow()) return;
        for (const file of metFiles) {
          const item = takes(file.name, false);
          const line = sent.picked ? fileLines.get(file) : undefined;
          const name = fileNames.get(file.name);
          if (line && name) nameLine(line, name);
          queueUpload(item ? { person, file, replacing: item.id } : { person, file, parent, name }, going.refresh, undefined, line);
        }
        for (const name of metFolders) {
          const named = folderNames.get(name) ?? name;
          const line = sent.picked ? folderLines.get(name) : undefined;
          if (line) nameLine(line, named);
          void uploadTree(inside(name), parent, named, takes(name, true), going, line ?? folderUpload(named, person, parent));
        }
      })().catch((error: unknown) => (metLines.forEach(dropLine), going.fail(error)));
    });
  })().catch(going.fail);
}

/**
 * A folder's files with their folders, its top made under `name`, or `into`
 * the one there: in a folder that was there, a folder or a file with the
 * same name is added to or gets a new version, as its top was asked.
 */
async function uploadTree(sent: Sent, parent: string, name: string, into: DriveFile | null, going: Going, line: FolderGoing): Promise<void> {
  type Place = { id: string; was: boolean };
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
  line.expect(sent.files.length + folders.size - 1, sent.files.reduce((sum, { file }) => sum + file.size, 0), sent.files.length);
  const places = new Map<string, Promise<Place>>();
  const place = (path: string): Promise<Place> => {
    const known = places.get(path);
    if (known) return known;
    const slash = path.lastIndexOf("/");
    const making = (async (): Promise<Place> => {
      if (line.signal.aborted) throw new DOMException("", "AbortError");
      if (slash < 0) {
        const top = into ?? (await api.createFolder(name, parent, line.person));
        line.made(top);
        return { id: top.id, was: into !== null };
      }
      const above = await place(path.slice(0, slash));
      const own = path.slice(slash + 1);
      const there = above.was ? (await itemsNamed([own], above.id)).get(own) : undefined;
      const folder = there && there.mimeType === FOLDER ? { id: there.id, was: true } : { id: (await api.createFolder(own, above.id, line.person)).id, was: false };
      line.landed(false);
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
      queueUpload(item && replaceable(item, false) ? { person: line.person, file, replacing: item.id } : { person: line.person, file, parent: folder.id }, going.refresh, line);
    }
  } catch (error) {
    if (line.signal.aborted) return;
    line.failed(error, () => void fill(path, files, place, line, going), files.length + (made || !path.includes("/") ? 0 : 1));
  }
}
