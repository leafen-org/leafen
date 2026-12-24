// The files the search box offers as the person types: those with the words in their names, the ones they used last first,
// and after them those that hold the words inside, best first, as the results have them.
import { api, quoted, type DriveFile } from "../api";

/** How long those found by name wait for the rest, so that the lines come together: past it they show by themselves. */
const REST_WAIT_MS = 250;

/** Tells `show` of the files found, at most so many, once or, where what is inside files takes longer to look through, twice. */
export async function suggested(terms: string[], words: string[], most: number, show: (files: DriveFile[]) => void): Promise<void> {
  const ask = (more: string[], best?: boolean) => api.suggest([...terms, ...more].join(" and "), most, best).then((answer) => answer.files, (): DriveFile[] => []);
  const inside = words.length ? ask([`fullText contains ${quoted(words.join(" "))}`], true) : Promise.resolve([]);
  const named = await ask(words.map((word) => `name contains ${quoted(word.replace(/"/g, ""))}`));
  if (named.length >= most) return show(named);
  const late = new Promise<null>((resolve) => window.setTimeout(() => resolve(null), REST_WAIT_MS));
  if ((await Promise.race([inside, late])) === null) show(named);
  const known = new Set(named.map((file) => file.id));
  show([...named, ...(await inside).filter((file) => !known.has(file.id))].slice(0, most));
}
