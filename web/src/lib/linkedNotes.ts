import { composedWords } from "./composedPastes";
import { filesAsZip } from "./filesAsZip";
import { readZipDirectory } from "./zipArchiveReader";

// Whether what is chosen holds notes that link each other as note apps write
// it — [[a note]], ![[a picture.png]] — which the file import keeps as they
// are written and the import toolbox's tools bring as links and pictures: of
// a ZIP, an Obsidian vault by its settings folder, any other by its notes,
// and a Logseq graph by its settings file among those; of notes chosen
// together, by a link to another of them.

/** The toolbox's tool, by its key, that keeps such notes' links. */
export type LinkedNotesTool = "markdown" | "logseq";

/** Fewer than this may be words about such links rather than notes joined by them. */
const LINKS_ENOUGH = 3;
const NOTES_READ = 60;
const NOTE_READ_MAX_BYTES = 1024 * 1024;
// A shell's "[[ -f file ]]" stands apart from its brackets; a link doesn't.
const LINK = /\[\[(?!\s)[^[\]\r\n]*[^[\]\r\n\s]\]\]/gu;

export async function linkedNotesTool(files: readonly File[]): Promise<LinkedNotesTool | null> {
  if (files.length > 1) return await linkEachOther(files) ? "markdown" : null;
  const file = files[0];
  if (!file || !/\.zip$/iu.test(file.name)) return null;
  try {
    const { entries, hiddenFolders } = await readZipDirectory(file);
    const notes = entries.filter(({ name, bytes }) => /\.(?:md|markdown)$/iu.test(name) && bytes <= NOTE_READ_MAX_BYTES);
    if (!notes.length) return null;
    if (hiddenFolders.has(".obsidian")) return "markdown";
    const text = new TextDecoder("utf-8");
    let links = 0;
    for (const note of notes.slice(0, NOTES_READ)) {
      links += (text.decode(await note.read()).match(LINK) ?? []).length;
      if (links >= LINKS_ENOUGH) return entries.some(({ name }) => /(?:^|\/)logseq\/config\.edn$/u.test(name)) ? "logseq" : "markdown";
    }
  } catch {
    // What can't be read is said by the import itself.
  }
  return null;
}

/** What the file import takes as a note chosen alone. */
const NOTE = /\.(?:md|markdown|mdown|mkd|txt)$/iu;
const nameKey = (name: string) => composedWords(name).toLowerCase();

/** Whether one of the files names another in a [[link]]: one is enough, as what it names is here. */
async function linkEachOther(files: readonly File[]) {
  const names = files.map((file) => nameKey(file.name));
  try {
    for (const [index, file] of files.entries()) {
      if (!NOTE.test(file.name) || file.size > NOTE_READ_MAX_BYTES) continue;
      const others = new Set(names.filter((_, other) => other !== index).flatMap((name) => [name, name.replace(NOTE, "")]));
      for (const [link] of (await file.text()).matchAll(LINK)) {
        // "[[folder/name#heading|words]]" names "name".
        const target = link.slice(2, -2).split(/[|#^]/u)[0]!.split("/").pop()!.trim();
        if (others.has(nameKey(target))) return true;
      }
    }
  } catch {
    // What can't be read is said by the import itself.
  }
  return false;
}

/**
 * What is chosen as the one ZIP a tool takes: a ZIP as it is, and notes chosen
 * together packed as `name`, which the tool names the move by. Each keeps its
 * own name there, one of the same name numbered, and a note its links find by
 * ".md".
 */
export async function linkedNotesZip(files: readonly File[], name: string): Promise<File> {
  if (files.length === 1) return files[0]!;
  const taken = new Set<string>();
  return filesAsZip(name, files.map((file) => {
    const extension = /\.(?:md|markdown)$/iu.exec(file.name)?.[0] ?? (NOTE.test(file.name) ? ".md" : /\.[^.]*$/u.exec(file.name)?.[0] ?? "");
    const stem = file.name.replace(/\.[^.]*$/u, "");
    let path = `${stem}${extension}`;
    for (let count = 2; taken.has(nameKey(path)); count += 1) path = `${stem} (${count})${extension}`;
    taken.add(nameKey(path));
    return { path, file };
  }));
}
