// A presentation's layouts as the lists of them picture each: where its title, its text and its pictures stand on the
// slide. The engine tells them by name alone, so they are read from the file as it was opened or saved last, the first
// time a list is opened and again once the file is another; one made since has its name and no picture yet.
import { entriesOf, partOf } from "../zip";

export type LayoutBox = { x: number; y: number; width: number; height: number; kind: "title" | "text" | "picture";
  /** Its words go down, or stand in its middle, as a title slide's. */
  down?: boolean; centred?: boolean };
export type LayoutPicture = { width: number; height: number; boxes: LayoutBox[] };

let bytesNow: () => Uint8Array | null = () => null;
let readOf: Uint8Array | null = null;
let kept = new Map<string, LayoutPicture>();
const heard = new Set<() => void>();

/** Where the file's bytes are had from: the editor's, as last opened or saved. */
export const layoutsFrom = (bytes: () => Uint8Array | null): void => void (bytesNow = bytes);
/** The layouts read by now, by their names; `heardOf` tells of another reading, and asks for one where the file is another. */
export const layoutPictures = () => kept;
export function heardOf(tell: () => void): () => void {
  heard.add(tell);
  const bytes = bytesNow();
  if (bytes && bytes !== readOf) {
    readOf = bytes;
    void read(bytes).then((pictures) => ((kept = pictures), heard.forEach((one) => one())), () => undefined);
  }
  return () => void heard.delete(tell);
}

/** The placeholders no list pictures: a slide's date, its footer and its number. */
const unseen = new Set(["dt", "ftr", "sldNum", "hdr"]);
const letters = new TextDecoder();
const under = (from: Element | Document, name: string) => from.getElementsByTagNameNS("*", name);
/** What a placeholder is known by: a layout's title is its master's title, whichever of the two kinds it is; one with no kind is of text. */
const typeOf = (mark: Element) => ({ ctrTitle: "title", subTitle: "body", "": "body", obj: "body" } as Record<string, string>)[mark.getAttribute("type") ?? ""] ?? mark.getAttribute("type")!;

async function read(bytes: Uint8Array): Promise<Map<string, LayoutPicture>> {
  const entries = new Map((entriesOf(bytes) ?? []).map((entry) => [entry.name, entry]));
  const xml = async (name: string) => {
    const entry = entries.get(name);
    return entry ? new DOMParser().parseFromString(letters.decode(await partOf(bytes, entry)), "application/xml") : null;
  };
  const size = under((await xml("ppt/presentation.xml")) ?? new Document(), "sldSz")[0];
  const [width, height] = [Number(size?.getAttribute("cx")) || 12192000, Number(size?.getAttribute("cy")) || 6858000];
  const masters = new Map<string, Promise<Map<string, Element>>>();
  /** A master's placeholders by their kinds: where a layout's stand that say no place of their own. */
  const masterOf = async (layout: string) => {
    const relations = await xml(layout.replace("slideLayouts/", "slideLayouts/_rels/") + ".rels");
    const target = [...under(relations ?? new Document(), "Relationship")].find((one) => one.getAttribute("Type")?.endsWith("/slideMaster"))?.getAttribute("Target") ?? "";
    const name = `ppt/slideMasters/${target.split("/").pop()}`;
    const placed = async () => new Map([...under((await xml(name)) ?? new Document(), "sp")].flatMap((shape) => [...under(shape, "ph")].map((mark) => [typeOf(mark), shape] as const)));
    if (!masters.has(name)) masters.set(name, placed());
    return masters.get(name)!;
  };
  const pictures = new Map<string, LayoutPicture>();
  await Promise.all([...entries.keys()].filter((name) => /^ppt\/slideLayouts\/slideLayout\d+\.xml$/u.test(name)).map(async (part) => {
    const [layout, master] = await Promise.all([xml(part), masterOf(part)]);
    const name = layout && under(layout, "cSld")[0]?.getAttribute("name");
    if (!name || pictures.has(name)) return;
    const boxes = [...under(layout, "sp"), ...under(layout, "pic")].flatMap((shape): LayoutBox[] => {
      const mark = under(shape, "ph")[0];
      if (!mark || unseen.has(mark.getAttribute("type") ?? "")) return [];
      const type = typeOf(mark);
      const place = under(shape, "xfrm")[0] ?? (master.get(type) && under(master.get(type)!, "xfrm")[0]);
      const [at, extent] = [place && under(place, "off")[0], place && under(place, "ext")[0]];
      if (!at || !extent) return [];
      const [x, y, wide, high] = [at.getAttribute("x"), at.getAttribute("y"), extent.getAttribute("cx"), extent.getAttribute("cy")].map(Number);
      const kind = type === "title" ? "title" : type === "pic" || type === "media" || type === "clipArt" ? "picture" : "text";
      return [{ x: x / width, y: y / height, width: wide / width, height: high / height, kind,
        down: mark.getAttribute("orient") === "vert", centred: ["ctrTitle", "subTitle"].includes(mark.getAttribute("type") ?? "") }];
    });
    pictures.set(name, { width, height, boxes });
  }));
  return pictures;
}
