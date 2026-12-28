// What Leafen Drive's archive of a folder — the folder as one ZIP, as the
// person downloads it, or as Leafen hands a vault from their drive — says it
// couldn't put in: the drive lists the files it couldn't read in a text file
// at the ZIP's top, beside the folder, one a line: the file's path in the
// ZIP, a tab and the drive's reason. The list is told here, once, by where it
// is and what it says, not by its name, which the drive gives in the
// language of whoever downloads it and may change: a file at the top of a ZIP
// that otherwise holds one folder, whose lines name files in that folder.

// A list is a few lines a file; anything larger at the top is a file of the person's.
const LIST_MOST = 4 * 1024 * 1024;

/**
 * The drive's lists among a ZIP's entries (`names`, without its folders'
 * own entries) and the files they name, by their paths in the folder:
 * `{ lists: [entry names], unread: [paths] }`, both empty when the ZIP
 * isn't such an archive or the drive put everything in.
 */
export async function driveUnread(zip, names) {
  const none = { lists: [], unread: [] };
  const tops = names.filter((name) => !name.includes("/"));
  const folders = new Set(names.filter((name) => name.includes("/")).map((name) => name.split("/")[0]));
  if (tops.length === 0 || folders.size !== 1) return none;
  const inside = `${[...folders][0]}/`;
  const unread = [];
  for (const top of tops) {
    if (zip.size(top) > LIST_MOST) return none;
    // A line with no tab goes on the reason above it, which a line break may split.
    const lines = (await zip.text(top)).split("\n").map((line) => line.replace(/\r$/u, "")).filter((line) => line.trim() !== "");
    const named = lines.filter((line) => line.includes("\t")).map((line) => line.slice(0, line.indexOf("\t")));
    if (!lines[0]?.includes("\t") || !named.every((path) => path.startsWith(inside) && path.length > inside.length)) return none;
    unread.push(...named.map((path) => path.slice(inside.length)));
  }
  return { lists: tops, unread: [...new Set(unread)] };
}

/**
 * The files the drive couldn't read as one of a bundle's losses: how many,
 * and their paths in the folder, as many as fit what a loss may say
 * (`more(names, count)` says how many more there are). When they don't all
 * fit there, each is one of its places too, for the move's report to list.
 */
export function unreadLoss(paths, { what, more }) {
  // What a bundle's loss may say of why (docs/bundle.md).
  const MOST = 500;
  const runes = (text) => [...text].length;
  const shown = paths.map((path) => (runes(path) > 120 ? `${[...path].slice(0, 119).join("")}…` : path));
  let why = "";
  let names = "";
  let named = 0;
  for (let count = 1; count <= shown.length; count += 1) {
    names = count === 1 ? shown[0] : `${names}, ${shown[count - 1]}`;
    const line = count === shown.length ? names : more(names, shown.length - count);
    if (runes(line) > MOST) break;
    why = line;
    named = count;
  }
  return { what, why, count: paths.length, names: named < paths.length ? paths : [] };
}
