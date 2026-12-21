// A presentation's file cut down, as Make a copy › Selected slides makes its
// copy: the slides not chosen taken out — from the list of slides, its
// sections and the parts that are theirs alone, their speaker notes with
// them —, and, where asked, every speaker note left out.
import { entriesOf, partOf } from "./zip";
import { zipOf } from "./menus/bookFiles";

const text = (bytes: Uint8Array) => new TextDecoder().decode(bytes);
const said = (tag: string, name: string) => new RegExp(`\\s${name}="([^"]*)"`, "u").exec(tag)?.[1];
/** Where a relationship of a part in folder points, as a path in the file. */
const resolved = (folder: string, target: string) => {
  if (target.startsWith("/")) return target.slice(1);
  const path = folder.split("/");
  for (const step of target.split("/")) step === ".." ? path.pop() : step !== "." && path.push(step);
  return path.join("/");
};

/** The slides a show has, by their places in the file from 0: all but those hidden in it (skipped, as the original says). */
export async function slidesShown(bytes: Uint8Array): Promise<number[]> {
  const entries = new Map((entriesOf(bytes) ?? []).map((entry) => [entry.name, entry]));
  const part = async (name: string) => {
    const entry = entries.get(name);
    return entry ? text(await partOf(bytes, entry)) : "";
  };
  const targets = new Map([...(await part("ppt/_rels/presentation.xml.rels")).matchAll(/<Relationship\b[^>]*\/>/gu)].map(([tag]) => [said(tag, "Id"), resolved("ppt", said(tag, "Target") ?? "")]));
  const listed = [...(await part("ppt/presentation.xml")).matchAll(/<p:sldId\b[^>]*\/>/gu)].map(([tag]) => targets.get(said(tag, "r:id")) ?? "");
  const hidden = await Promise.all(listed.map(async (name) => /^(?:0|false)$/u.test(said(/<p:sld\b[^>]*>/u.exec(await part(name))?.[0] ?? "", "show") ?? "")));
  return listed.flatMap((_, at) => (hidden[at] ? [] : [at]));
}

/** The file with only the slides at `keep` (from 0, in the file's order), and without speaker notes where `notes` is false. */
export async function slidesOnly(bytes: Uint8Array, keep: number[], notes = true): Promise<Uint8Array> {
  const entries = entriesOf(bytes);
  if (!entries) return bytes;
  const parts = new Map<string, Uint8Array>();
  for (const entry of entries) parts.set(entry.name, await partOf(bytes, entry));
  const presentation = text(parts.get("ppt/presentation.xml") ?? new Uint8Array());
  const relsOf = text(parts.get("ppt/_rels/presentation.xml.rels") ?? new Uint8Array());
  const targets = new Map([...relsOf.matchAll(/<Relationship\b[^>]*\/>/gu)].map(([tag]) => [said(tag, "Id"), resolved("ppt", said(tag, "Target") ?? "")]));
  const listed = [...presentation.matchAll(/<p:sldId\b[^>]*\/>/gu)].map(([tag]) => ({ tag, id: said(tag, "id"), rel: said(tag, "r:id") }));
  const dropped = listed.filter((_, at) => !keep.includes(at));
  const gone = new Set<string>();
  for (const { rel } of dropped) {
    const slide = targets.get(rel);
    if (!slide) continue;
    gone.add(slide);
    const slideRels = slide.replace(/([^/]+)$/u, "_rels/$1.rels");
    gone.add(slideRels);
    // Its speaker notes go with it.
    for (const [tag] of text(parts.get(slideRels) ?? new Uint8Array()).matchAll(/<Relationship\b[^>]*\/>/gu)) {
      if (!/\/notesSlide"/u.test(tag)) continue;
      const note = resolved("ppt/slides", said(tag, "Target") ?? "");
      gone.add(note).add(note.replace(/([^/]+)$/u, "_rels/$1.rels"));
    }
  }
  if (!notes) for (const name of parts.keys()) if (/^ppt\/notesSlides\//u.test(name)) gone.add(name);
  const droppedIds = new Set(dropped.map(({ id }) => id));
  const droppedRels = new Set(dropped.map(({ rel }) => rel));
  const files: [string, Uint8Array][] = [];
  for (const [name, part] of parts) {
    if (gone.has(name)) continue;
    let changed: string | null = null;
    if (name === "ppt/presentation.xml") {
      changed = presentation.replace(/<p:sldId\b[^>]*\/>/gu, (tag) => (droppedIds.has(said(tag, "id")) ? "" : tag))
        .replace(/<p14:sldId\b[^>]*\/>/gu, (tag) => (droppedIds.has(said(tag, "id")) ? "" : tag));
    } else if (name === "ppt/_rels/presentation.xml.rels") {
      changed = relsOf.replace(/<Relationship\b[^>]*\/>/gu, (tag) => (droppedRels.has(said(tag, "Id")) ? "" : tag));
    } else if (name === "[Content_Types].xml") {
      changed = text(part).replace(/<Override\b[^>]*\/>/gu, (tag) => (gone.has((said(tag, "PartName") ?? "").replace(/^\//u, "")) ? "" : tag));
    } else if (/^ppt\/slides\/_rels\//u.test(name) && !notes) {
      changed = text(part).replace(/<Relationship\b[^>]*Type="[^"]*\/notesSlide"[^>]*\/>/gu, "");
    }
    files.push([name, changed === null ? part : new TextEncoder().encode(changed)]);
  }
  // The content types first, as Office files keep them.
  files.sort(([one], [other]) => Number(other === "[Content_Types].xml") - Number(one === "[Content_Types].xml"));
  return zipOf(files);
}
