// What an upload is of: files, each with its path from where it was picked
// or dropped, and the folders with no file in them. A folder picked with the
// input says its files' paths itself; one dropped on the page is walked.

export type Sent = { files: { file: File; path: string }[]; folders: string[]; /** Chosen in the browser's window, not dropped. */ picked?: boolean };

export function pickedFiles(files: File[], picked = true): Sent {
  return { files: files.map((file) => ({ file, path: file.webkitRelativePath || file.name })), folders: [], picked };
}

/** What was dropped. The entries are taken at once, as the event lets go of them when it ends. */
export async function droppedFiles(data: DataTransfer): Promise<Sent> {
  const entries = [...data.items].map((item) => (item.kind === "file" ? item.webkitGetAsEntry?.() : null)).filter((entry): entry is FileSystemEntry => !!entry);
  if (!entries.length) return pickedFiles([...data.files], false);
  const sent: Sent = { files: [], folders: [] };
  await Promise.all(entries.map((entry) => walk(entry, "", sent)));
  return sent;
}

async function walk(entry: FileSystemEntry, above: string, sent: Sent): Promise<void> {
  const path = above + entry.name;
  if (entry.isFile) {
    const file = await new Promise<File>((resolve, reject) => (entry as FileSystemFileEntry).file(resolve, reject));
    sent.files.push({ file, path });
    return;
  }
  const reader = (entry as FileSystemDirectoryEntry).createReader();
  const inside: FileSystemEntry[] = [];
  // A folder is read a hundred or so at a time, until nothing more comes.
  for (;;) {
    const more = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject));
    if (!more.length) break;
    inside.push(...more);
  }
  if (!inside.length) sent.folders.push(path);
  for (const next of inside) await walk(next, `${path}/`, sent);
}
