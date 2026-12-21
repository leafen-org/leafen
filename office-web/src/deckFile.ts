// What a deck read keeps in its file beside what its slides draw: each
// slide's words and its speaker notes, in the slides' order — read from the
// file's parts, as a deck only read has no engine to ask.
import { entriesOf, partOf } from "./zip";

/** A part of the file as text, by its name; empty for one it hasn't. */
type Part = (name: string) => Promise<string>;

function partsOf(bytes: Uint8Array): Part {
  const entries = entriesOf(bytes) ?? [];
  return async (name) => {
    const entry = entries.find((one) => one.name === name);
    return entry ? new TextDecoder().decode(await partOf(bytes, entry)) : "";
  };
}

/** Where each of a link list's targets is, by its ID. */
const targetsOf = (links: string) => new Map([...links.matchAll(/<Relationship\b[^>]*>/gu)].map(([tag]) => [/\bId="([^"]+)"/u.exec(tag)?.[1], /\bTarget="([^"]+)"/u.exec(tag)?.[1]]));

/** The slides' parts, in the deck's order: ppt/slides/slideN.xml. */
async function slidePaths(part: Part): Promise<string[]> {
  const [deck, links] = await Promise.all([part("ppt/presentation.xml"), part("ppt/_rels/presentation.xml.rels")]);
  const targets = targetsOf(links);
  return [...deck.matchAll(/<p:sldId\b[^>]*\br:id="([^"]+)"/gu)].map(([, id]) => `ppt/${(targets.get(id) ?? "").replace(/^\/?ppt\//u, "")}`);
}

const said = new DOMParser();
/** A run's words as written, its entities read. */
const wordsOf = (text: string) => said.parseFromString(`<a>${text}</a>`, "text/xml").documentElement.textContent ?? "";

/** The words of each of a deck's slides, in their order, from the file. */
export async function slideWords(bytes: Uint8Array): Promise<string[]> {
  const part = partsOf(bytes);
  return Promise.all((await slidePaths(part)).map(async (path) => {
    const xml = await part(path);
    // Its runs' words as they are drawn, one after another.
    return [...xml.matchAll(/<a:t>([^<]*)<\/a:t>/gu)].map(([, text]) => wordsOf(text)).join("");
  }));
}

/** How wide a deck's slides are at 100%, as the original draws them: their width in the file (EMU) at 96 to the inch. */
export async function slideWidthOf(bytes: Uint8Array): Promise<number> {
  const cx = /<p:sldSz\b[^>]*\bcx="(\d+)"/u.exec(await partsOf(bytes)("ppt/presentation.xml"))?.[1];
  return cx ? Number(cx) / 9525 : 0;
}

/** The folder a part is in and a target named from it, as a path from the package's root. */
function resolved(from: string, target: string): string {
  if (target.startsWith("/")) return target.slice(1);
  const parts = from.split("/").slice(0, -1);
  for (const piece of target.split("/")) {
    if (piece === "..") parts.pop();
    else if (piece !== ".") parts.push(piece);
  }
  return parts.join("/");
}

/**
 * Each slide's speaker notes, in the slides' order: the paragraphs of its
 * notes page's body, as the original shows them under the slide; none for a
 * slide without notes.
 */
export async function slideNotes(bytes: Uint8Array): Promise<string[][]> {
  const part = partsOf(bytes);
  return Promise.all((await slidePaths(part)).map(async (path) => {
    const links = await part(path.replace(/([^/]+)$/u, "_rels/$1.rels"));
    const target = [...targetsOf(links).values()].find((one) => one && /notesSlide/u.test(one));
    if (!target) return [];
    const notes = said.parseFromString(await part(resolved(path, target)), "application/xml");
    // The body's placeholder holds the notes; the slide's picture and its number stand in others.
    const body = [...notes.getElementsByTagName("p:sp")].find((shape) => [...shape.getElementsByTagName("p:ph")].some((holder) => holder.getAttribute("type") === "body"));
    return [...(body?.getElementsByTagName("a:p") ?? [])].map((paragraph) => [...paragraph.getElementsByTagName("a:t")].map((run) => run.textContent ?? "").join(""));
  }).map((notes) => notes.catch(() => [])));
}

/** A deck's theme as its theme builder lists it: the slide master, its theme's name, and its layouts in their order. */
export type DeckTheme = { path: string; theme: string; xml: string; layouts: { path: string; name: string; xml: string }[] };

/** A part's links, by the part's own path. */
const linksOf = (part: Part, path: string) => part(path.replace(/([^/]+)$/u, "_rels/$1.rels")).then(targetsOf);
/** The name a part gives itself, its entities read. */
const nameIn = (xml: string, tag: string) => wordsOf(new RegExp(`<${tag}\\b[^>]*\\bname="([^"]*)"`, "u").exec(xml)?.[1] ?? "");

/** The deck's slide masters, each with its theme's name and its layouts, in the order the deck and each master list them. */
export async function deckThemes(bytes: Uint8Array): Promise<DeckTheme[]> {
  const part = partsOf(bytes);
  const [deck, links] = await Promise.all([part("ppt/presentation.xml"), part("ppt/_rels/presentation.xml.rels")]);
  const targets = targetsOf(links);
  const masters = [...deck.matchAll(/<p:sldMasterId\b[^>]*\br:id="([^"]+)"/gu)].map(([, id]) => `ppt/${(targets.get(id) ?? "").replace(/^\/?ppt\//u, "")}`);
  return Promise.all(masters.map(async (path) => {
    const [xml, own] = await Promise.all([part(path), linksOf(part, path)]);
    const theme = [...own.values()].find((one) => one && /theme\d*\.xml$/u.test(one));
    const layouts = await Promise.all([...xml.matchAll(/<p:sldLayoutId\b[^>]*\br:id="([^"]+)"/gu)].map(async ([, id]) => {
      const at = resolved(path, own.get(id) ?? "");
      const layout = await part(at);
      return { path: at, name: nameIn(layout, "p:cSld"), xml: layout };
    }));
    return { path, xml, theme: theme ? nameIn(await part(resolved(path, theme)), "a:theme") : "", layouts };
  }));
}
