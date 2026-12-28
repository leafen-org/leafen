// What Bear, Joplin, Craft, Roam and other tools export as a folder of
// Markdown notes (as a ZIP), and an Obsidian vault's folder, through the
// shared notes converter: the tool is told by what its export holds, and its
// own syntax is made Markdown first — Bear's TextBundles and ::highlights::,
// Roam's to-dos, ^^highlights^^, __italics__ and ((block references)).
// Joplin's and Craft's exports, and a vault's notes, are Markdown as they are.

import { driveUnread, unreadLoss } from "./drive-archive.js";
import { notesBundle } from "./notes-convert.js";
import { readZip } from "./zip.js";

const TEXT_BUNDLE = /^(.*?)([^/]+)\.textbundle\/(.+)$/u;
// A vault holds Obsidian's settings in a ".obsidian" folder.
const VAULT_SETTINGS = /(^|\/)\.obsidian\//u;
// What moves of an export: not its hidden files and folders, nor what a Mac's ZIP keeps beside them.
const shown = (path) => !path.split("/").some((part) => part.startsWith(".") || part === "__MACOSX");

/** Which tool made the export, by its folders and its notes. */
export function exportTool(paths, sample) {
  if (paths.some((path) => /\.textbundle\//u.test(path))) return "bear";
  if (paths.some((path) => /(^|\/)_resources\//u.test(path))) return "joplin";
  if (/\{\{\[\[(TODO|DONE)\]\]\}\}|\(\([\w-]{9}\)\)/u.test(sample)) return "roam";
  return "markdown";
}

/** A tool's syntax as Markdown, counting what has no place. */
function rewriter(tool, labels) {
  if (tool === "bear") {
    return (text) => text.replace(/::(?=\S)([^:\n]+?\S)::/gu, "==$1==");
  }
  if (tool === "roam") {
    return (text, path, lose) => text
      .replace(/\{\{\[\[TODO\]\]\}\}\s*|\{\{TODO\}\}\s*/gu, "[ ] ")
      .replace(/\{\{\[\[DONE\]\]\}\}\s*|\{\{DONE\}\}\s*/gu, "[x] ")
      .replace(/^(\s*)-\s+\[( |x)\]\s/gmu, "$1- [$2] ")
      .replace(/\^\^(?=\S)([^\n]+?\S)\^\^/gu, "==$1==")
      .replace(/(^|[^_])__(?=\S)([^_\n]+?\S)__(?!_)/gu, "$1*$2*")
      .replace(/\(\(([\w-]{9})\)\)/gu, (reference) => {
        lose(labels.lossBlockRef, labels.lossRoamRefWhy, 1, reference);
        return "";
      });
  }
  return (text) => text;
}

/**
 * An export's ZIP as a bundle; `progress(done, total)` follows the notes.
 * `earlier` are the sources moved from this card before (importSource.earlier),
 * and `vaultName` the name of a vault's folder the ZIP holds when Leafen
 * handed it from the person's drive rather than the person chose it. What
 * stops the reading of a vault — one Leafen handed, or a ZIP whose names
 * say it is one — comes marked `vault`, for the screen to say it of a vault,
 * as every card that moves one says it.
 */
export async function markdownToolBundle(file, options) {
  const read = { vault: Boolean(options.vaultName) };
  try {
    return await toolBundle(file, options, read);
  } catch (error) {
    if (read.vault && error && typeof error === "object") error.vault = true;
    throw error;
  }
}

async function toolBundle(file, { labels, earlier = [], vaultName = "", progress = () => undefined }, read) {
  const zip = await readZip(file);
  // A ZIP the drive made of a folder lists beside it what the drive couldn't
  // read: not a file of the folder's, but the files it names counted, by name.
  const drive = await driveUnread(zip, zip.names.filter(shown));
  const names = zip.names.filter((name) => shown(name) && !drive.lists.includes(name));
  // A vault Leafen handed is one (its settings folder may be empty), and so
  // is a folder holding Obsidian's settings, read or not.
  read.vault ||= zip.names.some((name) => VAULT_SETTINGS.test(name) && !name.startsWith("__MACOSX/"))
    || drive.unread.some((path) => VAULT_SETTINGS.test(path));
  const vault = read.vault;
  if (!names.some((name) => /\.(md|markdown)$/iu.test(name))) throw new Error(vault ? labels.vaultNoNotes : labels.noMarkdown);
  const unread = drive.unread.filter(shown);
  const missing = unread.length ? [unreadLoss(unread, { what: labels.lossDriveUnread, more: labels.lossDriveUnreadMore })] : [];
  // The export's one top folder, if it has one, is the folder moved; a
  // vault's folder Leafen handed is its ZIP's top folder and keeps the name
  // the drive gives it.
  const tops = new Set(names.map((name) => name.split("/")[0]));
  const folders = [...new Set(names.filter((name) => name.includes("/")).map((name) => name.split("/")[0]))];
  const nested = tops.size === 1 && names.every((name) => name.includes("/"));
  const prefix = vaultName && folders.length === 1 ? `${folders[0]}/` : nested ? `${[...tops][0]}/` : "";
  const name = vaultName || (nested ? [...tops][0] : file.name.replace(/\.zip$/iu, ""));
  if (vault) {
    // A vault's files as they are, under the name every Leafen Obsidian card
    // gives a vault, so a vault moved through another goes on here; one this
    // card moved before as a Markdown export goes on under that name. What
    // it can't carry is said of a vault, as every card that moves one says it.
    const files = names.filter((entry) => entry.startsWith(prefix))
      .map((entry) => ({ path: entry.slice(prefix.length), size: zip.size(entry), read: () => zip.bytes(entry) }));
    const sourceId = earlier.includes(`markdown:${name}`) && !earlier.includes(`obsidian:${name}`) ? `markdown:${name}` : `obsidian:${name}`;
    const made = await notesBundle({ name, files }, { labels: { ...labels, ...labels.vaultLosses }, sourceId, progress, missing });
    return { ...made, tool: "obsidian" };
  }
  const sample = (await Promise.all(names.filter((entry) => /\.(md|markdown)$/iu.test(entry)).slice(0, 20).map((entry) => zip.text(entry)))).join("\n");
  const tool = exportTool(names, sample);
  // A Bear TextBundle is a folder holding text.md and its assets: the note and a folder beside it.
  const files = names.map((entry) => {
    let path = entry.slice(prefix.length);
    const bundle = TEXT_BUNDLE.exec(path);
    if (bundle) path = /^text\.(md|markdown)$/iu.test(bundle[3]) ? `${bundle[1]}${bundle[2]}.md` : `${bundle[1]}${bundle[2]}.assets/${bundle[3].replace(/^assets\//u, "")}`;
    return { path: path.replace(/\.markdown$/iu, ".md"), size: zip.size(entry), read: () => zip.bytes(entry) };
  }).filter((entry) => entry.path && !entry.path.endsWith("/info.json"));
  const rewrite = rewriter(tool, labels);
  const textBundles = tool === "bear"
    ? (text, path, lose) => rewrite(text.replace(/\]\((?:\.\/)?assets\//gu, `](${encodeURIComponent(path.split("/").pop().replace(/\.md$/u, ""))}.assets/`), path, lose)
    : rewrite;
  const made = await notesBundle({ name, files }, { labels, sourceId: `markdown:${name}`, rewrite: textBundles, progress, missing });
  return { ...made, tool };
}
